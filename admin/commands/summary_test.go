// Copyright (C) 2023 Percona LLC
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//  http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package commands

import (
	"archive/zip"
	"bytes"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/percona/pmm/admin/agentlocal"
	"github.com/percona/pmm/admin/pkg/flags"
)

func TestSummary(t *testing.T) {
	agentlocal.SetTransport(true, agentlocal.DefaultPMMAgentListenPort)

	f, err := os.CreateTemp(t.TempDir(), "pmm-admin-test-summary-*.zip")
	require.NoError(t, err)
	filename := f.Name()
	t.Logf("Using temp file: %s", filename)

	require.NoError(t, f.Close())

	t.Run("Summary default", func(t *testing.T) {
		cmd := &SummaryCommand{
			Filename: filename,
		}
		res, err := cmd.RunCmdWithContext(t.Context(), &flags.GlobalFlags{})
		require.NoError(t, err)
		expected := &summaryResult{
			Filename: filename,
		}
		assert.Equal(t, expected, res)
	})

	t.Run("Summary skip server", func(t *testing.T) {
		cmd := &SummaryCommand{
			Filename:   filename,
			SkipServer: true,
		}
		res, err := cmd.RunCmdWithContext(t.Context(), &flags.GlobalFlags{})
		require.NoError(t, err)
		expected := &summaryResult{
			Filename: filename,
		}
		assert.Equal(t, expected, res)
	})

	t.Run("Summary pprof", func(t *testing.T) {
		if os.Getenv("DEVCONTAINER") == "" {
			t.Skip("can be tested only inside devcontainer")
		}

		cmd := &SummaryCommand{
			Filename:   filename,
			SkipServer: true,
			Pprof:      true,
		}
		res, err := cmd.RunCmdWithContext(t.Context(), &flags.GlobalFlags{})
		require.NoError(t, err)
		expected := &summaryResult{
			Filename: filename,
		}

		// Check there is a pprof dir with data inside the zip file
		reader, err := zip.OpenReader(filename)
		require.NoError(t, err)
		assert.Equal(t, expected, res)

		hasPprofDir := false

		for _, file := range reader.File {
			if filepath.Dir(file.Name) == "pprof" {
				hasPprofDir = true
				break
			}
		}

		assert.True(t, hasPprofDir)
	})
}

func TestAddClientDataAgentVersion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/local/Status" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"agent_id": "pmm-agent-id", "agent_version": "3.12.0", "server_info": {"url": "https://127.0.0.1:443/"}}`))
	}))
	t.Cleanup(srv.Close)

	_, portS, err := net.SplitHostPort(srv.Listener.Addr().String())
	require.NoError(t, err)
	port, err := strconv.ParseUint(portS, 10, 32)
	require.NoError(t, err)
	agentlocal.SetTransport(false, uint32(port))
	t.Cleanup(func() { agentlocal.SetTransport(false, agentlocal.DefaultPMMAgentListenPort) })

	var buf bytes.Buffer
	zipW := zip.NewWriter(&buf)
	addClientData(t.Context(), zipW)
	require.NoError(t, zipW.Close())

	zipR, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	require.NoError(t, err)
	f, err := zipR.Open("client/pmm-agent-version.txt")
	require.NoError(t, err)
	b, err := io.ReadAll(f)
	require.NoError(t, err)
	assert.Equal(t, "3.12.0\n", string(b))
}
