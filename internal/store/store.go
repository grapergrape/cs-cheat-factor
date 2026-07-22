package store

import "github.com/yourname/cs2-demo-reviewer/internal/model"

type Store interface {
	CreateJob(job model.Job) error
	UpdateJob(job model.Job) error
	GetJob(id string) (model.Job, bool)
	ListJobs(limit int) []model.Job
	PutMatch(report model.MatchReport) error
	GetMatch(id string) (model.MatchReport, bool)
	ListMatches(limit int) []model.MatchReport
	DeleteMatch(id string) error
	IsImported(key string) bool
	MarkImported(key, jobID string) error
}
