package cmd

import (
	"github.com/stretchr/testify/require"
	"os"
	"path/filepath"
	"testing"
)

func TestCommunityPersist(t *testing.T) {
	d := t.TempDir()
	for _, sub := range []string{"data", "storage"} {
		require.NoError(t, os.Mkdir(filepath.Join(d, sub), 0700))
	}
	t.Setenv("FF_ADMIN_INITIAL", "")
	_, err := provision(d)
	require.Error(t, err)
	t.Setenv("FF_ADMIN_INITIAL", "test-initial-testing")
	key, err := provision(d)
	require.NoError(t, err)
	v, err := os.ReadFile(key)
	require.NoError(t, err)
	require.NoError(t, os.Rename(filepath.Join(d, "data", "initialize"), filepath.Join(d, "data", "installed")))
	_, err = provision(d)
	require.NoError(t, err)
	v2, err := os.ReadFile(key)
	require.NoError(t, err)
	require.Equal(t, v, v2)
	require.NoError(t, os.Remove(key))
	_, err = provision(d)
	require.Error(t, err)
	for _, s := range []string{"mysql", "sys", "x y", "information_schema", "x`", "a;"} {
		require.False(t, validFinanceDB(s, "app"))
	}
	require.False(t, validFinanceDB("books", "ROOT"))
	require.True(t, validFinanceDB("ff_2", "app"))
}
