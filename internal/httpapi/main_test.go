package httpapi_test

import (
	"os"
	"testing"

	"github.com/neil1taylor/virtlens/internal/xlsxworker/workertest"
)

func TestMain(m *testing.M) {
	code := m.Run()
	workertest.Clean()
	os.Exit(code)
}
