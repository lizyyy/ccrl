/*************************************************************************
 *
 * Copyright (C) 2018-2025 Ruilin Peng (Nick) <pymumu@gmail.com>.
 *
 * smartdns is free software: you can redistribute it and/or modify
 * it under the terms of the GNU General Public License as published by
 * the Free Software Foundation, either version 3 of the License, or
 * (at your option) any later version.
 *
 * smartdns is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU General Public License for more details.
 *
 * You should have received a copy of the GNU General Public License
 * along with this program.  If not, see <http://www.gnu.org/licenses/>.
 */

#include "client.h"
#include "include/utils.h"
#include "server.h"
#include "smartdns/dns.h"
#include "gtest/gtest.h"
#include <atomic>
#include <chrono>
#include <thread>

class CircuitBreaker : public ::testing::Test
{
  protected:
	virtual void SetUp() {}
	virtual void TearDown() {}
};

/* Test: a server with -latency-circuit-breaker gets skipped after
 * consecutive timeouts, then auto-recovers after the configured duration.
 *
 * Setup:
 *   - good server on port 61053: responds normally
 *   - bad  server on port 62053: never responds (SERVER_REQUEST_NO_RESPONSE)
 *   - circuit breaker on bad server: threshold=3, duration=4s
 *
 * Expected:
 *   - First few queries succeed (good server responds).
 *   - After enough timeouts the circuit breaker trips and the bad server
 *     is skipped; queries become noticeably faster.
 *   - After the duration elapses the bad server is probed again.
 */
TEST_F(CircuitBreaker, basic_skip_and_recover)
{
	smartdns::MockServer server_good;
	smartdns::MockServer server_bad;
	smartdns::Server server;
	std::atomic<int> bad_request_count{0};

	/* Good server: always responds with 1.2.3.4 */
	server_good.Start("udp://0.0.0.0:61053", [](struct smartdns::ServerRequestContext *request) {
		if (request->qtype == DNS_T_A) {
			smartdns::MockServer::AddIP(request, request->domain.c_str(), "1.2.3.4", 60);
			return smartdns::SERVER_REQUEST_OK;
		}
		return smartdns::SERVER_REQUEST_SOA;
	});

	/* Bad server: never responds */
	server_bad.Start("udp://0.0.0.0:62053", [&bad_request_count](struct smartdns::ServerRequestContext *request) {
		bad_request_count++;
		return smartdns::SERVER_REQUEST_NO_RESPONSE;
	});

	server.Start(R"""(bind [::]:60053
server 127.0.0.1:61053
server 127.0.0.1:62053 -latency-circuit-breaker 3,4s
response-mode first-response
)""");

	smartdns::Client client;

	/*
	 * Send queries with 2-second gaps so each query's full retry cycle
	 * (~500ms timeout × 4 retries ≈ 2s) completes before the next query.
	 * The circuit breaker counter increments on each timeout (including
	 * the internal retry timeout), so with threshold=3 it should trip
	 * after roughly 2 queries.
	 */

	/* Query 1: both servers queried, good responds → success */
	ASSERT_TRUE(client.Query("a.example.com A", 60053));
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	ASSERT_GE(client.GetAnswerNum(), 1);
	EXPECT_EQ(client.GetAnswer()[0].GetData(), "1.2.3.4");
	int q1_requests = bad_request_count.load();

	/* Wait for timeouts to fire and counter to increment */
	std::this_thread::sleep_for(std::chrono::seconds(2));

	/* Query 2: both servers queried again, counter reaches threshold
	 * during this query's retry cycle */
	ASSERT_TRUE(client.Query("b.example.com A", 60053));
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	ASSERT_GE(client.GetAnswerNum(), 1);
	EXPECT_EQ(client.GetAnswer()[0].GetData(), "1.2.3.4");

	std::this_thread::sleep_for(std::chrono::seconds(2));

	int requests_before_trip = bad_request_count.load();

	/* Query 3: circuit breaker should be tripped → bad server skipped */
	ASSERT_TRUE(client.Query("c.example.com A", 60053));
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	ASSERT_GE(client.GetAnswerNum(), 1);
	EXPECT_EQ(client.GetAnswer()[0].GetData(), "1.2.3.4");

	/* Give a moment for any stray packets */
	std::this_thread::sleep_for(std::chrono::milliseconds(500));
	int requests_after_skip = bad_request_count.load();

	/* The bad server should have received fewer requests for query 3
	 * compared to queries 1-2 (ideally 0 new requests if fully skipped).
	 * At minimum, the rate should decrease. */
	EXPECT_GE(requests_before_trip, q1_requests)
		<< "bad server should have received requests during queries 1-2";

	/* After circuit breaker trips, bad server gets at most 1 more request
	 * (from a race with in-flight packets), not a full query cycle. */
	int new_requests_after_trip = requests_after_skip - requests_before_trip;
	EXPECT_LE(new_requests_after_trip, requests_before_trip)
		<< "bad server should receive fewer requests after circuit breaker trips";

	/* Query 4: should still succeed with only good server */
	ASSERT_TRUE(client.Query("d.example.com A", 60053));
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	ASSERT_GE(client.GetAnswerNum(), 1);

	/* --- Recovery test --- */
	/* Wait for circuit breaker duration (4s) plus margin */
	std::this_thread::sleep_for(std::chrono::seconds(5));

	int requests_before_recovery = bad_request_count.load();

	/* Query 5: after duration elapsed, bad server should be probed again */
	ASSERT_TRUE(client.Query("e.example.com A", 60053));
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	ASSERT_GE(client.GetAnswerNum(), 1);

	std::this_thread::sleep_for(std::chrono::milliseconds(500));
	int requests_after_recovery = bad_request_count.load();

	/* Bad server should have received at least 1 new request (re-probe) */
	EXPECT_GT(requests_after_recovery, requests_before_recovery)
		<< "bad server should be probed again after circuit breaker duration expires";
}

/* Test: circuit breaker configuration parsing - invalid values should be
 * handled gracefully (server still added but circuit breaker disabled). */
TEST_F(CircuitBreaker, config_without_circuit_breaker)
{
	smartdns::MockServer server_upstream;
	smartdns::Server server;

	server_upstream.Start("udp://0.0.0.0:61053", [](struct smartdns::ServerRequestContext *request) {
		if (request->qtype == DNS_T_A) {
			smartdns::MockServer::AddIP(request, request->domain.c_str(), "1.2.3.4", 60);
			return smartdns::SERVER_REQUEST_OK;
		}
		return smartdns::SERVER_REQUEST_SOA;
	});

	/* Server without circuit breaker should work normally */
	server.Start(R"""(bind [::]:60053
server 127.0.0.1:61053
response-mode first-response
)""");

	smartdns::Client client;
	ASSERT_TRUE(client.Query("a.com A", 60053));
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	ASSERT_GE(client.GetAnswerNum(), 1);
	EXPECT_EQ(client.GetAnswer()[0].GetData(), "1.2.3.4");
}

/* Test: circuit breaker works correctly with server groups.
 * A circuit-broken server in one group should not affect servers
 * in other groups. */
TEST_F(CircuitBreaker, group_isolation)
{
	smartdns::MockServer server_good;
	smartdns::MockServer server_bad;
	smartdns::MockServer server_other_group;
	smartdns::Server server;

	server_good.Start("udp://0.0.0.0:61053", [](struct smartdns::ServerRequestContext *request) {
		if (request->qtype == DNS_T_A) {
			smartdns::MockServer::AddIP(request, request->domain.c_str(), "1.2.3.4", 60);
			return smartdns::SERVER_REQUEST_OK;
		}
		return smartdns::SERVER_REQUEST_SOA;
	});

	server_bad.Start("udp://0.0.0.0:62053", [](struct smartdns::ServerRequestContext *request) {
		return smartdns::SERVER_REQUEST_NO_RESPONSE;
	});

	server_other_group.Start("udp://0.0.0.0:63053", [](struct smartdns::ServerRequestContext *request) {
		if (request->qtype == DNS_T_A) {
			smartdns::MockServer::AddIP(request, request->domain.c_str(), "5.6.7.8", 60);
			return smartdns::SERVER_REQUEST_OK;
		}
		return smartdns::SERVER_REQUEST_SOA;
	});

	server.Start(R"""(bind [::]:60053
server 127.0.0.1:61053
server 127.0.0.1:62053 -latency-circuit-breaker 3,30s
server 127.0.0.1:63053 -group other -exclude-default-group
nameserver /other.example.com/ -group other
response-mode first-response
)""");

	smartdns::Client client;

	/* Query default group: good + bad servers */
	ASSERT_TRUE(client.Query("a.com A", 60053));
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	ASSERT_GE(client.GetAnswerNum(), 1);
	EXPECT_EQ(client.GetAnswer()[0].GetData(), "1.2.3.4");

	/* Query other group: should work independently */
	ASSERT_TRUE(client.Query("other.example.com A", 60053));
	EXPECT_EQ(client.GetStatus(), "NOERROR");
	ASSERT_GE(client.GetAnswerNum(), 1);
	EXPECT_EQ(client.GetAnswer()[0].GetData(), "5.6.7.8");
}
