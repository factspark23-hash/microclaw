package cron

import (
	"log"
	"sync"

	"github.com/robfig/cron/v3"

	"github.com/microclaw/internal/config"
)

type Scheduler struct {
	cron    *cron.Cron
	mu      sync.Mutex
	jobs    map[string]cron.EntryID
	handler func(agentName, sessionKey, message string) (string, error)
}

func NewScheduler(handler func(agentName, sessionKey, message string) (string, error)) *Scheduler {
	return &Scheduler{
		cron:    cron.New(),
		jobs:    make(map[string]cron.EntryID),
		handler: handler,
	}
}

func (s *Scheduler) Start() {
	s.cron.Start()
}

func (s *Scheduler) Stop() {
	s.cron.Stop()
}

func (s *Scheduler) LoadJobs(jobs []config.CronJob) {
	s.mu.Lock()
	defer s.mu.Unlock()

	for _, j := range jobs {
		if !j.Enabled {
			continue
		}
		s.addJob(j)
	}
}

func (s *Scheduler) AddJob(j config.CronJob) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	// Remove existing if any
	if id, ok := s.jobs[j.Name]; ok {
		s.cron.Remove(id)
	}

	s.addJob(j)
	return nil
}

func (s *Scheduler) RemoveJob(name string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if id, ok := s.jobs[name]; ok {
		s.cron.Remove(id)
		delete(s.jobs, name)
	}
}

func (s *Scheduler) ListJobs() []string {
	s.mu.Lock()
	defer s.mu.Unlock()

	names := make([]string, 0, len(s.jobs))
	for name := range s.jobs {
		names = append(names, name)
	}
	return names
}

func (s *Scheduler) addJob(j config.CronJob) {
	sessionKey := "cron-" + j.Name

	id, err := s.cron.AddFunc(j.Schedule, func() {
		log.Printf("[cron] running job: %s", j.Name)
		resp, err := s.handler(j.Agent, sessionKey, j.Message)
		if err != nil {
			log.Printf("[cron] job %s error: %v", j.Name, err)
			return
		}
		log.Printf("[cron] job %s result: %s", j.Name, truncate(resp, 200))
	})
	if err != nil {
		log.Printf("[cron] failed to schedule job %s: %v", j.Name, err)
		return
	}

	s.jobs[j.Name] = id
	log.Printf("[cron] scheduled job: %s (%s)", j.Name, j.Schedule)
}

func truncate(s string, max int) string {
	if len(s) <= max {
		return s
	}
	return s[:max] + "..."
}
