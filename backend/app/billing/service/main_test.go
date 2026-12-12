package service

import (
	"os"
	"testing"

	"github.com/ai-dashboad/ai-panel/backend/internal/testpg"
)

func TestMain(m *testing.M) { os.Exit(testpg.Main(m)) }
