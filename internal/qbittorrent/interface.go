package qbittorrent

// TorrentClient is the interface for interacting with the qBittorrent API.
// Engine depends on this interface, enabling mock-based testing.
type TorrentClient interface {
	GetTorrents(filter string) ([]Torrent, error)
	GetServerState() (*ServerState, error)
	DeleteTorrents(hashes []string, deleteFiles bool) error
	PauseTorrents(hashes []string) error
	AddTags(hashes []string, tags string) error
}

// Compile-time check that *Client satisfies TorrentClient.
var _ TorrentClient = (*Client)(nil)
