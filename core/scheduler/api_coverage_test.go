package scheduler_test

import (
	"os"
	"time"

	"github.com/mudler/LocalAGI/core/scheduler"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
)

var _ = Describe("Scheduler API Coverage", func() {

	// ------------------------------------------------------------------
	// 1. Task 归属 — tasks are scoped to their agent
	// ------------------------------------------------------------------
	Describe("Task ownership (agent scoping)", func() {
		var (
			tempFile string
			store    scheduler.TaskStore
		)

		BeforeEach(func() {
			f, err := os.CreateTemp("", "ownership_test_*.json")
			Expect(err).NotTo(HaveOccurred())
			tempFile = f.Name()
			f.Close()

			store, err = scheduler.NewJSONStore(tempFile)
			Expect(err).NotTo(HaveOccurred())
		})

		AfterEach(func() {
			store.Close()
			os.Remove(tempFile)
		})

		It("returns only tasks that belong to the queried agent", func() {
			t1, _ := scheduler.NewTask("alice", "alice-prompt", scheduler.ScheduleTypeCron, "0 9 * * *")
			t2, _ := scheduler.NewTask("bob", "bob-prompt", scheduler.ScheduleTypeCron, "0 10 * * *")
			t3, _ := scheduler.NewTask("alice", "alice-prompt-2", scheduler.ScheduleTypeCron, "0 11 * * *")

			Expect(store.Create(t1)).To(Succeed())
			Expect(store.Create(t2)).To(Succeed())
			Expect(store.Create(t3)).To(Succeed())

			aliceTasks, err := store.GetByAgent("alice")
			Expect(err).NotTo(HaveOccurred())
			Expect(aliceTasks).To(HaveLen(2))
			for _, t := range aliceTasks {
				Expect(t.AgentName).To(Equal("alice"))
			}

			bobTasks, err := store.GetByAgent("bob")
			Expect(err).NotTo(HaveOccurred())
			Expect(bobTasks).To(HaveLen(1))
			Expect(bobTasks[0].ID).To(Equal(t2.ID))
		})

		It("returns an empty slice for an agent that has no tasks", func() {
			t, _ := scheduler.NewTask("alice", "prompt", scheduler.ScheduleTypeCron, "0 9 * * *")
			Expect(store.Create(t)).To(Succeed())

			tasks, err := store.GetByAgent("unknown-agent")
			Expect(err).NotTo(HaveOccurred())
			Expect(tasks).To(BeEmpty())
		})

		It("never leaks tasks from another agent via GetByAgent after updates", func() {
			t1, _ := scheduler.NewTask("alice", "a", scheduler.ScheduleTypeCron, "0 9 * * *")
			t2, _ := scheduler.NewTask("bob", "b", scheduler.ScheduleTypeCron, "0 10 * * *")
			Expect(store.Create(t1)).To(Succeed())
			Expect(store.Create(t2)).To(Succeed())

			// Mutate alice's task, then verify bob's view is unchanged.
			t1.Prompt = "updated"
			Expect(store.Update(t1)).To(Succeed())

			bobTasks, err := store.GetByAgent("bob")
			Expect(err).NotTo(HaveOccurred())
			Expect(bobTasks).To(HaveLen(1))
			Expect(bobTasks[0].Prompt).To(Equal("b"))
		})

		It("prevents cross-agent access when using the Scheduler facade", func() {
			executor := &MockExecutor{}
			sched := scheduler.NewScheduler(store, executor, time.Second)
			sched.Start()
			defer sched.Stop()

			aliceTask, _ := scheduler.NewTask("alice", "a", scheduler.ScheduleTypeCron, "0 9 * * *")
			Expect(sched.CreateTask(aliceTask)).To(Succeed())

			bobTasks, err := sched.GetTasksByAgent("bob")
			Expect(err).NotTo(HaveOccurred())
			Expect(bobTasks).To(BeEmpty())

			aliceTasks, err := sched.GetTasksByAgent("alice")
			Expect(err).NotTo(HaveOccurred())
			Expect(aliceTasks).To(HaveLen(1))
		})
	})

	// ------------------------------------------------------------------
	// 2. 非法 schedule — invalid schedules are rejected at creation time
	// ------------------------------------------------------------------
	Describe("Invalid schedule rejection", func() {
		It("rejects malformed cron expressions", func() {
			_, err := scheduler.NewTask("a", "p", scheduler.ScheduleTypeCron, "not-a-cron")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("invalid cron"))
		})

		It("rejects 6-field cron (seconds) expressions", func() {
			_, err := scheduler.NewTask("a", "p", scheduler.ScheduleTypeCron, "* * * * * *")
			Expect(err).To(HaveOccurred())
		})

		It("rejects non-numeric interval values", func() {
			_, err := scheduler.NewTask("a", "p", scheduler.ScheduleTypeInterval, "abc")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("invalid interval"))
		})

		It("rejects zero interval", func() {
			_, err := scheduler.NewTask("a", "p", scheduler.ScheduleTypeInterval, "0")
			Expect(err).To(HaveOccurred())
		})

		It("rejects negative interval", func() {
			_, err := scheduler.NewTask("a", "p", scheduler.ScheduleTypeInterval, "-1000")
			Expect(err).To(HaveOccurred())
		})

		It("rejects unparseable once durations", func() {
			_, err := scheduler.NewTask("a", "p", scheduler.ScheduleTypeOnce, "zzz")
			Expect(err).To(HaveOccurred())
		})

		It("rejects empty duration for once type", func() {
			_, err := scheduler.NewTask("a", "p", scheduler.ScheduleTypeOnce, "")
			Expect(err).To(HaveOccurred())
		})

		It("rejects unknown schedule types", func() {
			_, err := scheduler.NewTask("a", "p", scheduler.ScheduleType("weekly"), "monday")
			Expect(err).To(HaveOccurred())
			Expect(err.Error()).To(ContainSubstring("unknown schedule type"))
		})

		It("rejects empty schedule type", func() {
			_, err := scheduler.NewTask("a", "p", "", "value")
			Expect(err).To(HaveOccurred())
		})

		It("accepts valid cron expression", func() {
			task, err := scheduler.NewTask("a", "p", scheduler.ScheduleTypeCron, "*/5 * * * *")
			Expect(err).NotTo(HaveOccurred())
			Expect(task.NextRun).NotTo(BeZero())
		})

		It("accepts valid interval in milliseconds", func() {
			task, err := scheduler.NewTask("a", "p", scheduler.ScheduleTypeInterval, "60000")
			Expect(err).NotTo(HaveOccurred())
			Expect(task.NextRun).To(BeTemporally("~", time.Now().Add(60*time.Second), 5*time.Second))
		})

		It("accepts valid once duration with day syntax", func() {
			task, err := scheduler.NewTask("a", "p", scheduler.ScheduleTypeOnce, "1d12h")
			Expect(err).NotTo(HaveOccurred())
			Expect(task.NextRun).To(BeTemporally("~", time.Now().Add(36*time.Hour), 5*time.Second))
		})
	})

	// ------------------------------------------------------------------
	// 3. 重启持久化 — tasks and runs survive store restarts
	// ------------------------------------------------------------------
	Describe("Restart persistence", func() {
		var tempFile string

		BeforeEach(func() {
			f, err := os.CreateTemp("", "persist_test_*.json")
			Expect(err).NotTo(HaveOccurred())
			tempFile = f.Name()
			f.Close()
		})

		AfterEach(func() {
			os.Remove(tempFile)
		})

		It("survives a store restart with all tasks intact", func() {
			store1, err := scheduler.NewJSONStore(tempFile)
			Expect(err).NotTo(HaveOccurred())

			t1, _ := scheduler.NewTask("agent1", "p1", scheduler.ScheduleTypeCron, "0 9 * * *")
			t2, _ := scheduler.NewTask("agent2", "p2", scheduler.ScheduleTypeInterval, "5000")
			Expect(store1.Create(t1)).To(Succeed())
			Expect(store1.Create(t2)).To(Succeed())
			store1.Close()

			// Re-open from the same file
			store2, err := scheduler.NewJSONStore(tempFile)
			Expect(err).NotTo(HaveOccurred())
			defer store2.Close()

			all, err := store2.GetAll()
			Expect(err).NotTo(HaveOccurred())
			Expect(all).To(HaveLen(2))

			got1, err := store2.Get(t1.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got1.AgentName).To(Equal("agent1"))
			Expect(got1.Prompt).To(Equal("p1"))

			got2, err := store2.Get(t2.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got2.ScheduleType).To(Equal(scheduler.ScheduleTypeInterval))
		})

		It("persists task status changes (e.g. paused) across restarts", func() {
			store1, err := scheduler.NewJSONStore(tempFile)
			Expect(err).NotTo(HaveOccurred())

			t, _ := scheduler.NewTask("a", "p", scheduler.ScheduleTypeCron, "0 9 * * *")
			Expect(store1.Create(t)).To(Succeed())

			t.Status = scheduler.TaskStatusPaused
			Expect(store1.Update(t)).To(Succeed())
			store1.Close()

			store2, err := scheduler.NewJSONStore(tempFile)
			Expect(err).NotTo(HaveOccurred())
			defer store2.Close()

			got, err := store2.Get(t.ID)
			Expect(err).NotTo(HaveOccurred())
			Expect(got.Status).To(Equal(scheduler.TaskStatusPaused))
		})

		It("persists task runs (execution history) across restarts", func() {
			store1, err := scheduler.NewJSONStore(tempFile)
			Expect(err).NotTo(HaveOccurred())

			t, _ := scheduler.NewTask("a", "p", scheduler.ScheduleTypeCron, "0 9 * * *")
			Expect(store1.Create(t)).To(Succeed())

			run1 := scheduler.NewTaskRun(t.ID)
			run1.Status = "success"
			run1.Result = "first run"
			run1.DurationMs = 100
			Expect(store1.LogRun(run1)).To(Succeed())

			run2 := scheduler.NewTaskRun(t.ID)
			run2.Status = "error"
			run2.Error = "timeout"
			run2.DurationMs = 5000
			Expect(store1.LogRun(run2)).To(Succeed())
			store1.Close()

			store2, err := scheduler.NewJSONStore(tempFile)
			Expect(err).NotTo(HaveOccurred())
			defer store2.Close()

			runs, err := store2.GetRuns(t.ID, 100)
			Expect(err).NotTo(HaveOccurred())
			Expect(runs).To(HaveLen(2))

			// Runs are returned newest-first
			Expect(runs[0].ID).To(Equal(run2.ID))
			Expect(runs[0].Status).To(Equal("error"))
			Expect(runs[1].ID).To(Equal(run1.ID))
			Expect(runs[1].Status).To(Equal("success"))
		})

		It("survives delete + restart: deleted task does not reappear", func() {
			store1, err := scheduler.NewJSONStore(tempFile)
			Expect(err).NotTo(HaveOccurred())

			t1, _ := scheduler.NewTask("a", "keep", scheduler.ScheduleTypeCron, "0 9 * * *")
			t2, _ := scheduler.NewTask("a", "remove", scheduler.ScheduleTypeCron, "0 10 * * *")
			Expect(store1.Create(t1)).To(Succeed())
			Expect(store1.Create(t2)).To(Succeed())
			Expect(store1.Delete(t2.ID)).To(Succeed())
			store1.Close()

			store2, err := scheduler.NewJSONStore(tempFile)
			Expect(err).NotTo(HaveOccurred())
			defer store2.Close()

			all, err := store2.GetAll()
			Expect(err).NotTo(HaveOccurred())
			Expect(all).To(HaveLen(1))
			Expect(all[0].ID).To(Equal(t1.ID))

			_, err = store2.Get(t2.ID)
			Expect(err).To(HaveOccurred())
		})
	})

	// ------------------------------------------------------------------
	// 4. Run history limit — GetRuns honors the limit parameter
	// ------------------------------------------------------------------
	Describe("Run history limit", func() {
		var (
			tempFile string
			store    scheduler.TaskStore
			taskID   string
		)

		BeforeEach(func() {
			f, err := os.CreateTemp("", "runs_limit_test_*.json")
			Expect(err).NotTo(HaveOccurred())
			tempFile = f.Name()
			f.Close()

			store, err = scheduler.NewJSONStore(tempFile)
			Expect(err).NotTo(HaveOccurred())

			task, _ := scheduler.NewTask("a", "p", scheduler.ScheduleTypeCron, "0 9 * * *")
			Expect(store.Create(task)).To(Succeed())
			taskID = task.ID

			// Seed 10 runs with distinct timestamps so ordering is deterministic.
			for i := 0; i < 10; i++ {
				run := scheduler.NewTaskRun(taskID)
				run.Status = "success"
				run.Result = "run"
				// tiny sleep so RunAt is strictly monotonic
				time.Sleep(time.Millisecond)
				Expect(store.LogRun(run)).To(Succeed())
			}
		})

		AfterEach(func() {
			store.Close()
			os.Remove(tempFile)
		})

		It("returns exactly `limit` runs when more exist", func() {
			runs, err := store.GetRuns(taskID, 3)
			Expect(err).NotTo(HaveOccurred())
			Expect(runs).To(HaveLen(3))
		})

		It("returns all runs when limit exceeds the total", func() {
			runs, err := store.GetRuns(taskID, 100)
			Expect(err).NotTo(HaveOccurred())
			Expect(runs).To(HaveLen(10))
		})

		It("returns runs in newest-first order", func() {
			runs, err := store.GetRuns(taskID, 10)
			Expect(err).NotTo(HaveOccurred())
			for i := 1; i < len(runs); i++ {
				Expect(runs[i-1].RunAt).To(BeTemporally(">=", runs[i].RunAt))
			}
		})

		It("returns exactly 1 run when limit is 1", func() {
			runs, err := store.GetRuns(taskID, 1)
			Expect(err).NotTo(HaveOccurred())
			Expect(runs).To(HaveLen(1))
		})

		It("returns empty slice when limit is 0", func() {
			runs, err := store.GetRuns(taskID, 0)
			Expect(err).NotTo(HaveOccurred())
			Expect(runs).To(BeEmpty())
		})

		It("returns empty slice for unknown task IDs", func() {
			runs, err := store.GetRuns("does-not-exist", 10)
			Expect(err).NotTo(HaveOccurred())
			Expect(runs).To(BeEmpty())
		})

		It("respects limit through the Scheduler facade", func() {
			executor := &MockExecutor{}
			sched := scheduler.NewScheduler(store, executor, time.Second)
			// No need to start — we only call GetTaskRuns which delegates to store.

			runs, err := sched.GetTaskRuns(taskID, 5)
			Expect(err).NotTo(HaveOccurred())
			Expect(runs).To(HaveLen(5))
		})
	})
})
