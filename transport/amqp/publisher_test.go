package amqp_test

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"
	"time"

	amqptransport "github.com/go-kit/kit/transport/amqp"
	amqp "github.com/rabbitmq/amqp091-go"
)

// mockAcknowledger tracks Ack and Nack calls on deliveries.
type mockAcknowledger struct {
	mu    sync.Mutex
	acks  []uint64
	nacks []nackRecord
}

type nackRecord struct {
	tag     uint64
	requeue bool
}

func (a *mockAcknowledger) Ack(tag uint64, multiple bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.acks = append(a.acks, tag)
	return nil
}

func (a *mockAcknowledger) Nack(tag uint64, multiple bool, requeue bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.nacks = append(a.nacks, nackRecord{tag: tag, requeue: requeue})
	return nil
}

func (a *mockAcknowledger) Reject(tag uint64, requeue bool) error {
	return nil
}

// requeueAcknowledger puts the delivery back into a channel on Nack+requeue,
// simulating broker requeue behavior for concurrent publisher tests.
type requeueAcknowledger struct {
	mu      sync.Mutex
	acked   bool
	nackCnt int
	ch      chan amqp.Delivery
	d       amqp.Delivery
}

func (a *requeueAcknowledger) Ack(tag uint64, multiple bool) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.acked = true
	return nil
}

func (a *requeueAcknowledger) Nack(tag uint64, multiple bool, requeue bool) error {
	a.mu.Lock()
	a.nackCnt++
	a.mu.Unlock()
	if requeue {
		a.ch <- a.d
	}
	return nil
}

func (a *requeueAcknowledger) Reject(tag uint64, requeue bool) error {
	return nil
}

// sharedMockChannel returns the same delivery channel from every Consume call,
// simulating multiple consumers on a single shared reply queue.
type sharedMockChannel struct {
	f          func(exchange, key string, mandatory, immediate bool)
	c          chan<- amqp.Publishing
	deliveries chan amqp.Delivery
}

func (ch *sharedMockChannel) Publish(exchange, key string, mandatory, immediate bool, msg amqp.Publishing) error {
	ch.f(exchange, key, mandatory, immediate)
	ch.c <- msg
	return nil
}

func (ch *sharedMockChannel) Consume(queue, consumer string, autoAck, exclusive, noLocal, noWait bool, args amqp.Table) (<-chan amqp.Delivery, error) {
	return ch.deliveries, nil
}

var (
	defaultContentType     = ""
	defaultContentEncoding = ""
)

// TestBadEncode tests if encode errors are handled properly.
func TestBadEncode(t *testing.T) {
	ch := &mockChannel{f: nullFunc}
	q := &amqp.Queue{Name: "some queue"}
	pub := amqptransport.NewPublisher(
		ch,
		q,
		func(context.Context, *amqp.Publishing, interface{}) error { return errors.New("err!") },
		func(context.Context, *amqp.Delivery) (response interface{}, err error) { return struct{}{}, nil },
	)
	errChan := make(chan error, 1)
	var err error
	go func() {
		_, err := pub.Endpoint()(context.Background(), struct{}{})
		errChan <- err

	}()
	select {
	case err = <-errChan:
		break

	case <-time.After(100 * time.Millisecond):
		t.Fatal("Timed out waiting for result")
	}
	if err == nil {
		t.Error("expected error")
	}
	if want, have := "err!", err.Error(); want != have {
		t.Errorf("want %s, have %s", want, have)
	}
}

// TestBadDecode tests if decode errors are handled properly.
func TestBadDecode(t *testing.T) {
	cid := "correlation"
	ch := &mockChannel{
		f: nullFunc,
		c: make(chan amqp.Publishing, 1),
		deliveries: []amqp.Delivery{
			amqp.Delivery{
				CorrelationId: cid,
			},
		},
	}
	q := &amqp.Queue{Name: "some queue"}

	pub := amqptransport.NewPublisher(
		ch,
		q,
		func(context.Context, *amqp.Publishing, interface{}) error { return nil },
		func(context.Context, *amqp.Delivery) (response interface{}, err error) {
			return struct{}{}, errors.New("err!")
		},
		amqptransport.PublisherBefore(
			amqptransport.SetCorrelationID(cid),
		),
	)

	var err error
	errChan := make(chan error, 1)
	go func() {
		_, err := pub.Endpoint()(context.Background(), struct{}{})
		errChan <- err

	}()

	select {
	case err = <-errChan:
		break

	case <-time.After(100 * time.Millisecond):
		t.Fatal("Timed out waiting for result")
	}

	if err == nil {
		t.Error("expected error")
	}
	if want, have := "err!", err.Error(); want != have {
		t.Errorf("want %s, have %s", want, have)
	}
}

// TestPublisherTimeout ensures that the publisher timeout mechanism works.
func TestPublisherTimeout(t *testing.T) {
	ch := &mockChannel{
		f:          nullFunc,
		c:          make(chan amqp.Publishing, 1),
		deliveries: []amqp.Delivery{}, // no reply from mock subscriber
	}
	q := &amqp.Queue{Name: "some queue"}

	pub := amqptransport.NewPublisher(
		ch,
		q,
		func(context.Context, *amqp.Publishing, interface{}) error { return nil },
		func(context.Context, *amqp.Delivery) (response interface{}, err error) {
			return struct{}{}, nil
		},
		amqptransport.PublisherTimeout(50*time.Millisecond),
	)

	var err error
	errChan := make(chan error, 1)
	go func() {
		_, err := pub.Endpoint()(context.Background(), struct{}{})
		errChan <- err

	}()

	select {
	case err = <-errChan:
		break

	case <-time.After(100 * time.Millisecond):
		t.Fatal("timed out waiting for result")
	}

	if err == nil {
		t.Error("expected error")
	}
	if want, have := context.DeadlineExceeded.Error(), err.Error(); want != have {
		t.Errorf("want %s, have %s", want, have)
	}
}

func TestSuccessfulPublisher(t *testing.T) {
	cid := "correlation"
	mockReq := testReq{437}
	mockRes := testRes{
		Squadron: mockReq.Squadron,
		Name:     names[mockReq.Squadron],
	}
	b, err := json.Marshal(mockRes)
	if err != nil {
		t.Fatal(err)
	}
	reqChan := make(chan amqp.Publishing, 1)
	ch := &mockChannel{
		f: nullFunc,
		c: reqChan,
		deliveries: []amqp.Delivery{
			amqp.Delivery{
				CorrelationId: cid,
				Body:          b,
			},
		},
	}
	q := &amqp.Queue{Name: "some queue"}

	pub := amqptransport.NewPublisher(
		ch,
		q,
		testReqEncoder,
		testResDeliveryDecoder,
		amqptransport.PublisherBefore(
			amqptransport.SetCorrelationID(cid),
		),
	)
	var publishing amqp.Publishing
	var res testRes
	var ok bool
	resChan := make(chan interface{}, 1)
	errChan := make(chan error, 1)
	go func() {
		res, err := pub.Endpoint()(context.Background(), mockReq)
		if err != nil {
			errChan <- err
		} else {
			resChan <- res
		}
	}()

	select {
	case publishing = <-reqChan:
		break

	case <-time.After(100 * time.Millisecond):
		t.Fatal("timed out waiting for request")
	}
	if want, have := defaultContentType, publishing.ContentType; want != have {
		t.Errorf("want %s, have %s", want, have)
	}
	if want, have := defaultContentEncoding, publishing.ContentEncoding; want != have {
		t.Errorf("want %s, have %s", want, have)
	}

	select {
	case response := <-resChan:
		res, ok = response.(testRes)
		if !ok {
			t.Error("failed to assert endpoint response type")
		}
		break

	case err = <-errChan:
		break

	case <-time.After(100 * time.Millisecond):
		t.Fatal("timed out waiting for result")
	}

	if err != nil {
		t.Fatal(err)
	}
	if want, have := mockRes.Name, res.Name; want != have {
		t.Errorf("want %s, have %s", want, have)
	}
}

// TestSendAndForgetPublisher tests that the SendAndForgetDeliverer is working
func TestSendAndForgetPublisher(t *testing.T) {
	ch := &mockChannel{
		f:          nullFunc,
		c:          make(chan amqp.Publishing, 1),
		deliveries: []amqp.Delivery{}, // no reply from mock subscriber
	}
	q := &amqp.Queue{Name: "some queue"}

	pub := amqptransport.NewPublisher(
		ch,
		q,
		func(context.Context, *amqp.Publishing, interface{}) error { return nil },
		func(context.Context, *amqp.Delivery) (response interface{}, err error) {
			return struct{}{}, nil
		},
		amqptransport.PublisherDeliverer(amqptransport.SendAndForgetDeliverer),
		amqptransport.PublisherTimeout(50*time.Millisecond),
	)

	var err error
	errChan := make(chan error, 1)
	finishChan := make(chan bool, 1)
	go func() {
		_, err := pub.Endpoint()(context.Background(), struct{}{})
		if err != nil {
			errChan <- err
		} else {
			finishChan <- true
		}

	}()

	select {
	case <-finishChan:
		break
	case err = <-errChan:
		t.Errorf("unexpected error %s", err)
	case <-time.After(100 * time.Millisecond):
		t.Fatal("timed out waiting for result")
	}

}

// TestDefaultDelivererNacksUnmatchedMessages verifies that the DefaultDeliverer
// nacks with requeue deliveries whose CorrelationId does not match and only
// acks the matching delivery.
func TestDefaultDelivererNacksUnmatchedMessages(t *testing.T) {
	cid := "my-correlation-id"
	acker := &mockAcknowledger{}

	ch := &mockChannel{
		f: nullFunc,
		c: make(chan amqp.Publishing, 1),
		deliveries: []amqp.Delivery{
			{
				CorrelationId: "other-1",
				DeliveryTag:   1,
				Acknowledger:  acker,
			},
			{
				CorrelationId: "other-2",
				DeliveryTag:   2,
				Acknowledger:  acker,
			},
			{
				CorrelationId: cid,
				DeliveryTag:   3,
				Acknowledger:  acker,
			},
		},
	}
	q := &amqp.Queue{Name: "reply-queue"}

	pub := amqptransport.NewPublisher(
		ch,
		q,
		func(context.Context, *amqp.Publishing, interface{}) error { return nil },
		func(context.Context, *amqp.Delivery) (interface{}, error) {
			return struct{}{}, nil
		},
		amqptransport.PublisherBefore(
			amqptransport.SetCorrelationID(cid),
		),
	)

	errChan := make(chan error, 1)
	go func() {
		_, err := pub.Endpoint()(context.Background(), struct{}{})
		errChan <- err
	}()

	select {
	case err := <-errChan:
		if err != nil {
			t.Fatal("unexpected error:", err)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for result")
	}

	acker.mu.Lock()
	defer acker.mu.Unlock()

	// Should have nacked the two mismatched deliveries with requeue.
	if want, have := 2, len(acker.nacks); want != have {
		t.Fatalf("nack count: want %d, have %d", want, have)
	}
	for _, n := range acker.nacks {
		if !n.requeue {
			t.Errorf("nack for tag %d should have requeue=true", n.tag)
		}
	}
	if want, have := uint64(1), acker.nacks[0].tag; want != have {
		t.Errorf("first nack tag: want %d, have %d", want, have)
	}
	if want, have := uint64(2), acker.nacks[1].tag; want != have {
		t.Errorf("second nack tag: want %d, have %d", want, have)
	}

	// Should have acked only the matching delivery.
	if want, have := 1, len(acker.acks); want != have {
		t.Fatalf("ack count: want %d, have %d", want, have)
	}
	if want, have := uint64(3), acker.acks[0]; want != have {
		t.Errorf("ack tag: want %d, have %d", want, have)
	}
}

// TestConcurrentPublishersSharedQueue verifies that two publishers sharing
// a single reply queue each receive the correct response. Mismatched
// deliveries are nacked and requeued so the other publisher can consume them.
func TestConcurrentPublishersSharedQueue(t *testing.T) {
	cidA := "correlation-A"
	cidB := "correlation-B"

	shared := make(chan amqp.Delivery, 10)

	ackA := &requeueAcknowledger{ch: shared}
	ackB := &requeueAcknowledger{ch: shared}

	dA := amqp.Delivery{
		CorrelationId: cidA,
		DeliveryTag:   1,
		Acknowledger:  ackA,
		Body:          []byte(`{"s":424,"n":"tiger"}`),
	}
	ackA.d = dA

	dB := amqp.Delivery{
		CorrelationId: cidB,
		DeliveryTag:   2,
		Acknowledger:  ackB,
		Body:          []byte(`{"s":426,"n":"thunderbird"}`),
	}
	ackB.d = dB

	// Interleave: B's reply first, then A's reply.
	shared <- dB
	shared <- dA

	pubChan := make(chan amqp.Publishing, 10)
	ch := &sharedMockChannel{
		f:          nullFunc,
		c:          pubChan,
		deliveries: shared,
	}
	q := &amqp.Queue{Name: "shared-reply-queue"}

	pubA := amqptransport.NewPublisher(
		ch, q,
		func(context.Context, *amqp.Publishing, interface{}) error { return nil },
		testResDeliveryDecoder,
		amqptransport.PublisherBefore(amqptransport.SetCorrelationID(cidA)),
		amqptransport.PublisherTimeout(2*time.Second),
	)

	pubB := amqptransport.NewPublisher(
		ch, q,
		func(context.Context, *amqp.Publishing, interface{}) error { return nil },
		testResDeliveryDecoder,
		amqptransport.PublisherBefore(amqptransport.SetCorrelationID(cidB)),
		amqptransport.PublisherTimeout(2*time.Second),
	)

	type result struct {
		name string
		res  interface{}
		err  error
	}
	results := make(chan result, 2)

	go func() {
		res, err := pubA.Endpoint()(context.Background(), struct{}{})
		results <- result{name: "A", res: res, err: err}
	}()
	go func() {
		res, err := pubB.Endpoint()(context.Background(), struct{}{})
		results <- result{name: "B", res: res, err: err}
	}()

	for i := 0; i < 2; i++ {
		select {
		case r := <-results:
			if r.err != nil {
				t.Fatalf("Publisher %s returned error: %v", r.name, r.err)
			}
			res, ok := r.res.(testRes)
			if !ok {
				t.Fatalf("Publisher %s: failed to assert response type", r.name)
			}
			switch r.name {
			case "A":
				if want, have := "tiger", res.Name; want != have {
					t.Errorf("Publisher A response: want %s, have %s", want, have)
				}
			case "B":
				if want, have := "thunderbird", res.Name; want != have {
					t.Errorf("Publisher B response: want %s, have %s", want, have)
				}
			}
		case <-time.After(5 * time.Second):
			t.Fatal("timed out waiting for concurrent publishers")
		}
	}

	// Both publishers must have acked their matching delivery.
	ackA.mu.Lock()
	ackedA := ackA.acked
	ackA.mu.Unlock()
	ackB.mu.Lock()
	ackedB := ackB.acked
	ackB.mu.Unlock()

	if !ackedA {
		t.Error("delivery A was not acked")
	}
	if !ackedB {
		t.Error("delivery B was not acked")
	}
}
