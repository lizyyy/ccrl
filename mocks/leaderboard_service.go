package mocks

import (
	"github.com/muety/wakapi/models"
	"github.com/muety/wakapi/utils"
	"github.com/stretchr/testify/mock"
)

type LeaderboardServiceMock struct {
	mock.Mock
}

func (m *LeaderboardServiceMock) GetDefaultScope() *models.IntervalKey {
	args := m.Called()
	return args.Get(0).(*models.IntervalKey)
}

func (m *LeaderboardServiceMock) Schedule() {
	m.Called()
}

func (m *LeaderboardServiceMock) ComputeLeaderboard(users []*models.User, interval *models.IntervalKey, by []uint8) error {
	args := m.Called(users, interval, by)
	return args.Error(0)
}

func (m *LeaderboardServiceMock) ExistsAnyByUser(userId string) (bool, error) {
	args := m.Called(userId)
	return args.Bool(0), args.Error(1)
}

func (m *LeaderboardServiceMock) CountUsers(b bool) (int64, error) {
	args := m.Called(b)
	return args.Get(0).(int64), args.Error(1)
}

func (m *LeaderboardServiceMock) GetByInterval(interval *models.IntervalKey, pageParams *utils.PageParams, resolveUsers bool) (models.Leaderboard, error) {
	args := m.Called(interval, pageParams, resolveUsers)
	return args.Get(0).(models.Leaderboard), args.Error(1)
}

func (m *LeaderboardServiceMock) GetByIntervalAndUser(interval *models.IntervalKey, userId string, resolveUser bool) (models.Leaderboard, error) {
	args := m.Called(interval, userId, resolveUser)
	return args.Get(0).(models.Leaderboard), args.Error(1)
}

func (m *LeaderboardServiceMock) GetAggregatedByInterval(interval *models.IntervalKey, by *uint8, pageParams *utils.PageParams, resolveUsers bool) (models.Leaderboard, error) {
	args := m.Called(interval, by, pageParams, resolveUsers)
	return args.Get(0).(models.Leaderboard), args.Error(1)
}

func (m *LeaderboardServiceMock) GetAggregatedByIntervalAndUser(interval *models.IntervalKey, userId string, by *uint8, resolveUser bool) (models.Leaderboard, error) {
	args := m.Called(interval, userId, by, resolveUser)
	return args.Get(0).(models.Leaderboard), args.Error(1)
}

func (m *LeaderboardServiceMock) GenerateByUser(user *models.User, interval *models.IntervalKey) (*models.LeaderboardItem, error) {
	args := m.Called(user, interval)
	return args.Get(0).(*models.LeaderboardItem), args.Error(1)
}

func (m *LeaderboardServiceMock) GenerateAggregatedByUser(user *models.User, interval *models.IntervalKey, by uint8) ([]*models.LeaderboardItem, error) {
	args := m.Called(user, interval, by)
	return args.Get(0).([]*models.LeaderboardItem), args.Error(1)
}
