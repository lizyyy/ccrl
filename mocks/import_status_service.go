package mocks

import (
	"github.com/muety/wakapi/models"
	"github.com/stretchr/testify/mock"
)

type ImportStatusServiceMock struct {
	mock.Mock
}

func (m *ImportStatusServiceMock) GetImportStatus(user *models.User) (*models.ImportStatus, error) {
	args := m.Called(user)
	if args.Get(0) == nil {
		return nil, args.Error(1)
	}
	return args.Get(0).(*models.ImportStatus), args.Error(1)
}
