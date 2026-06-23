package engine

import (
	"context"

	"github.com/cookog/seedprune/internal/qbittorrent"
)

// ctx returns a background context — a shorthand for tests.
func ctx() context.Context { return context.Background() }

// boolPtr returns a pointer to b, useful for constructing config literals in tests.
func boolPtr(b bool) *bool { return &b }

// createTorrent builds a torrentWithHash for use in sort/strategy tests.
func createTorrent(size, addedOn int64, ratio, uploaded, seedingTime float64) *torrentWithHash {
	return &torrentWithHash{
		Torrent: qbittorrent.Torrent{
			Size:        size,
			AddedOn:     addedOn,
			Ratio:       ratio,
			Uploaded:    int64(uploaded),
			SeedingTime: int64(seedingTime),
		},
	}
}

// int64Ptr returns a pointer to i, useful for constructing config literals in tests.
func int64Ptr(i int64) *int64 { return &i }
