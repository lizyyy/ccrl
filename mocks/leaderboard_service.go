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

func (m *LeaderboardServiceMock) ComputeLeaderboard(users []*models.User, key *models.IntervalKey, types []uint8) error {
	args := m.Called(users, key, types)
	return args.Error(0)
}

func (m *LeaderboardServiceMock) ExistsAnyByUser(userId string) (bool, error) {
	args := m.Called(userId)
	return args.Bool(0), args.Error(1)
}

func (m *LeaderboardServiceMock) CountUsers(admin bool) (int64, error) {
	args := m.Called(admin)
	return args.Get(0).(int64), args.Error(1)
}

func (m *LeaderboardServiceMock) GetByInterval(key *models.IntervalKey, page *utils.PageParams, admin bool) (models.Leaderboard, error) {
	args := m.Called(key, page, admin)
	return args.Get(0).(models.Leaderboard), args.Error(1)
}

func (m *LeaderboardServiceMock) GetByIntervalAndUser(key *models.IntervalKey, userId string, admin bool) (models.Leaderboard, error) {
	args := m.Called(key, userId, admin)
	return args.Get(0).(models.Leaderboard), args.Error(1)
}

func (m *LeaderboardServiceMock) GetAggregatedByInterval(key *models.IntervalKey, by *uint8, page *utils.PageParams, admin bool) (models.Leaderboard, error) {
	args := m.Called(key, by, page, admin)
	return args.Get(0).(models.Leaderboard), args.Error(1)
}

func (m *LeaderboardServiceMock) GetAggregatedByIntervalAndUser(key *models.IntervalKey, userId string, by *uint8, admin bool) (models.Leaderboard, error) {
	args := m.Called(key, userId, by, admin)
	return args.Get(0).(models.Leaderboard), args.Error(1)
}

func (m *LeaderboardServiceMock) GenerateByUser(user *models.User, key *models.IntervalKey) (*models.LeaderboardItem, error) {
	args := m.Called(user, key)
	return args.Get(0).(*models.LeaderboardItem), args.Error(1)
}

func (m *LeaderboardServiceMock) GenerateAggregatedByUser(user *models.User, key *models.IntervalKey, by uint8) ([]*models.LeaderboardItem, error) {
	args := m.Called(user, key, by)
	return args.Get(0).([]*models.LeaderboardItem), args.Error(1)
}
