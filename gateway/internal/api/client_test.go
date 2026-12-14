package api

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"testing"

	pb "gateway/ledger/v1"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

var fixtureDir string
var compileFixture sync.Once
var fixtureErr error

func TestMain(m *testing.M) {
	code := m.Run()
	if fixtureDir != "" {
		os.RemoveAll(fixtureDir)
	}
	os.Exit(code)
}

// Run the real Ledger test server without linking either Ledger or its
// second copy of the protobuf descriptors into the Gateway test binary.
func testClient(t *testing.T, withCache bool) pb.LedgerServiceClient {
	t.Helper()
	compileFixture.Do(func() {
		fixtureDir, fixtureErr = os.MkdirTemp("", "taskgo-rpc-*")
		if fixtureErr != nil {
			return
		}
		cmd := exec.Command("go", "test", "-c", "-o", filepath.Join(fixtureDir, "fixture.exe"), ".")
		cmd.Dir = "../../../ledger"
		cmd.Stderr = os.Stderr
		fixtureErr = cmd.Run()
	})
	if fixtureErr != nil {
		t.Fatal(fixtureErr)
	}
	mode := "postgres"
	if withCache {
		mode = "redis"
	}
	cmd := exec.Command(filepath.Join(fixtureDir, "fixture.exe"), "-test.run=^TestRPCFixture$", "-test.timeout=30s")
	cmd.Env = append(os.Environ(), "TASKGO_RPC_FIXTURE="+mode)
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		input.Close()
		if err := cmd.Wait(); err != nil {
			t.Error(err)
		}
	})
	scanner := bufio.NewScanner(output)
	if !scanner.Scan() {
		t.Fatal("Ledger test server did not start", scanner.Err())
	}
	addr := scanner.Text()
	if addr == "SKIP" {
		t.Skip("test PostgreSQL or Redis unavailable")
	}
	conn, err := grpc.NewClient(addr, grpc.WithTransportCredentials(insecure.NewCredentials()))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	return pb.NewLedgerServiceClient(conn)
}
