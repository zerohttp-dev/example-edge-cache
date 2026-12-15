package tagindex

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/redis/go-redis/v9"
	"go.zerohttp.dev/zerohttp/v2/zhtest"
)

func newTestIndex(t *testing.T) (*Redis, *miniredis.Miniredis) {
	t.Helper()
	mr := miniredis.RunT(t)
	client := redis.NewClient(&redis.Options{Addr: mr.Addr()})
	t.Cleanup(func() { _ = client.Close() })
	return NewRedis(client, "edge:"), mr
}

func contains(values []string, want string) bool {
	return slices.Contains(values, want)
}

func TestAddAndKeys(t *testing.T) {
	index, _ := newTestIndex(t)
	ctx := context.Background()

	zhtest.AssertNoError(t, index.Add(ctx, "cache:a", []string{"home", "assets"}, time.Hour))
	zhtest.AssertNoError(t, index.Add(ctx, "cache:b", []string{"home"}, time.Hour))

	keys, err := index.Keys(ctx, "home")
	zhtest.AssertNoError(t, err)
	zhtest.AssertEqual(t, 2, len(keys))
	zhtest.AssertTrue(t, contains(keys, "cache:a"))
	zhtest.AssertTrue(t, contains(keys, "cache:b"))

	keys, err = index.Keys(ctx, "assets")
	zhtest.AssertNoError(t, err)
	zhtest.AssertEqual(t, 1, len(keys))
	zhtest.AssertEqual(t, "cache:a", keys[0])

	keys, err = index.Keys(ctx, "missing")
	zhtest.AssertNoError(t, err)
	zhtest.AssertEqual(t, 0, len(keys))
}

func TestAddWithoutTags(t *testing.T) {
	index, _ := newTestIndex(t)
	ctx := context.Background()

	zhtest.AssertNoError(t, index.Add(ctx, "cache:a", nil, time.Hour))
	zhtest.AssertNoError(t, index.Add(ctx, "cache:a", []string{}, time.Hour))

	keys, err := index.Keys(ctx, "anything")
	zhtest.AssertNoError(t, err)
	zhtest.AssertEqual(t, 0, len(keys))
}

func TestRemove(t *testing.T) {
	index, _ := newTestIndex(t)
	ctx := context.Background()

	zhtest.AssertNoError(t, index.Add(ctx, "cache:a", []string{"home"}, time.Hour))
	zhtest.AssertNoError(t, index.Remove(ctx, "home"))

	keys, err := index.Keys(ctx, "home")
	zhtest.AssertNoError(t, err)
	zhtest.AssertEqual(t, 0, len(keys))

	zhtest.AssertNoError(t, index.Remove(ctx, "home"))
}

func TestAddSetsTTL(t *testing.T) {
	index, mr := newTestIndex(t)
	ctx := context.Background()

	zhtest.AssertNoError(t, index.Add(ctx, "cache:a", []string{"thirty"}, 30*time.Minute))
	zhtest.AssertEqual(t, time.Hour+30*time.Minute, mr.TTL("edge:tags:thirty"))

	zhtest.AssertNoError(t, index.Add(ctx, "cache:a", []string{"zero"}, 0))
	zhtest.AssertEqual(t, time.Hour, mr.TTL("edge:tags:zero"))

	zhtest.AssertNoError(t, index.Add(ctx, "cache:a", []string{"two-hours"}, 2*time.Hour))
	zhtest.AssertEqual(t, 3*time.Hour, mr.TTL("edge:tags:two-hours"))
}
