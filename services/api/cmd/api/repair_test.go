package main

import (
	"errors"
	"testing"
	"time"

	"github.com/gravadigital/openparallax/api/internal/domain/vote"
	"github.com/gravadigital/openparallax/api/internal/storage/postgres"
	"github.com/stretchr/testify/assert"
)

// fakeSetupRepo records the calculator RepairResultsStage receives.
type fakeSetupRepo struct {
	calculate postgres.ResultsCalculator
	repaired  []postgres.RepairedEvent
	err       error
}

func (f *fakeSetupRepo) OpenVoting(string, *time.Time, *vote.VotingConfiguration, []*vote.Assignment) error {
	return nil
}

func (f *fakeSetupRepo) PublishResults(string, postgres.ResultsCalculator) (*vote.VotingResults, error) {
	return nil, nil
}

func (f *fakeSetupRepo) RepairResultsStage(calculate postgres.ResultsCalculator) ([]postgres.RepairedEvent, error) {
	f.calculate = calculate
	return f.repaired, f.err
}

func TestRepairResultsStageAtStartup(t *testing.T) {
	t.Run("[658-AC-01] the startup repairs the events in results without results with the results calculation", func(t *testing.T) {
		called := false
		calculate := func(postgres.ResultsRepositories, string) (*vote.VotingResults, error) {
			called = true
			return nil, nil
		}
		repo := &fakeSetupRepo{repaired: []postgres.RepairedEvent{
			{EventID: "a"}, {EventID: "b", BackToVoting: true, Reason: vote.ErrNoCompletedRankings},
		}}

		repairResultsStage(repo, calculate)

		if assert.NotNil(t, repo.calculate) {
			_, _ = repo.calculate(nil, "a")
		}
		assert.True(t, called, "the repair runs the calculator it was given")
	})

	t.Run("[658-AC-01] a failed repair does not stop the api", func(t *testing.T) {
		repo := &fakeSetupRepo{err: errors.New("database unavailable")}
		assert.NotPanics(t, func() { repairResultsStage(repo, nil) })
	})
}
