package qbittorrent

import "time"

// Torrent represents a torrent from the qBittorrent API.
type Torrent struct {
	Hash              string    `json:"hash"`
	Name              string    `json:"name"`
	State             string    `json:"state"`
	Category          string    `json:"category"`
	Tags              string    `json:"tags"`
	Tracker           string    `json:"tracker"`
	Size              int64     `json:"size"`               // bytes
	TotalSize         int64     `json:"total_size"`         // bytes
	Progress          float64   `json:"progress"`           // 0.0–1.0
	Ratio             float64   `json:"ratio"`              // share ratio
	Uploaded          int64     `json:"uploaded"`           // bytes
	Downloaded        int64     `json:"downloaded"`         // bytes
	UpSpeed           int64     `json:"upspeed"`            // bytes/s
	DlSpeed           int64     `json:"dlspeed"`            // bytes/s
	SeedingTime       int64     `json:"seeding_time"`       // seconds
	TimeActive        int64     `json:"time_active"`        // seconds
	AddedOn           int64     `json:"added_on"`           // unix timestamp
	CompletionOn      int64     `json:"completion_on"`      // unix timestamp
	LastActivity      int64     `json:"last_activity"`      // unix timestamp
	NumSeeds          int64     `json:"num_seeds"`          // connected seeds
	NumLeechs         int64     `json:"num_leechs"`         // connected leeches
	NumComplete       int64     `json:"num_complete"`       // seeds in swarm
	NumIncomplete     int64     `json:"num_incomplete"`     // leeches in swarm
	AmountLeft        int64     `json:"amount_left"`        // bytes
	Availability      float64   `json:"availability"`       // 0.0–1.0
	SavePath          string    `json:"save_path"`
	ContentPath       string    `json:"content_path"`
	MaxRatio          float64   `json:"max_ratio"`
	MaxSeedingTime    int64     `json:"max_seeding_time"`   // seconds
	IsPrivate         bool      `json:"isPrivate"`
	ForceStart        bool      `json:"force_start"`
	SuperSeeding      bool      `json:"super_seeding"`
}

// ServerState represents global server state from /sync/maindata.
type ServerState struct {
	FreeSpaceOnDisk int64 `json:"free_space_on_disk"` // bytes
	// Additional fields available if needed:
	// DlInfoSpeed int64 `json:"dl_info_speed"`
	// UpInfoSpeed int64 `json:"up_info_speed"`
}

// TransferInfo represents global transfer info.
type TransferInfo struct {
	ConnectionStatus string `json:"connection_status"`
	DlInfoSpeed      int64  `json:"dl_info_speed"`
	UpInfoSpeed      int64  `json:"up_info_speed"`
}

// SessionInfo holds the SID cookie for authenticated requests.
type SessionInfo struct {
	SID       string
	ExpiresAt time.Time
}
