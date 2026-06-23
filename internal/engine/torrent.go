package engine

import "github.com/cookog/seedprune/internal/qbittorrent"

// torrentWithHash wraps a qBittorrent torrent with bookkeeping fields:
// alreadyActed tracks whether a previous rule has already acted on this torrent.
type torrentWithHash struct {
	qbittorrent.Torrent
	alreadyActed bool
}
