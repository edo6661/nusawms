package infrastructure

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"

	"github.com/nusawms/wms-backend/internal/domain"
)

type MockCourierClient struct{}

func NewMockCourierClient() *MockCourierClient {
	return &MockCourierClient{}
}

func (c *MockCourierClient) CreateShipment(_ context.Context, _ domain.OutboundOrderSummary) (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate tracking suffix: %w", err)
	}
	return "NSX-" + strings.ToUpper(hex.EncodeToString(b[:])), nil
}
