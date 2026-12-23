package store

// Conversation 是本地会话摘要，时间均为毫秒时间戳。
type Conversation struct {
	CID          string
	Type         int
	Name         string
	Avatar       string
	PeerUID      string
	Status       int
	OwnerUID     string
	MemberCount  int
	MuteAll      bool
	InviteMode   int
	Notice       string
	Extra        []byte
	MyRole       int
	MyMutedUntil int64
	Left         bool
	MaxSeq       uint64
	SyncedSeq    uint64
	StartSeq     uint64
	MsgCount     uint64
	ReadSeq      uint64
	ReadMsgIndex uint64
	PeerReadSeq  uint64
	ClearSeq     uint64
	Pinned       bool
	PinnedAt     int64
	Muted        bool
	LastMsgSeq   uint64
	LastMsgAt    int64
	UpdatedAt    int64
}

// Message 是本地消息。Seq=0 表示尚未送达服务端。
type Message struct {
	CID         string
	Seq         uint64
	LocalID     int64
	MsgID       uint64
	ClientMsgID string
	SenderUID   string
	Type        int
	Content     []byte
	Status      int
	SendStatus  int
	Version     int
	MsgIndex    uint64
	Hidden      bool
	LocalExtra  []byte
	EditedAt    int64
	CreatedAt   int64
}

// HistoryGap 是大历史空洞，拉取补齐后删除。
type HistoryGap struct {
	CID     string
	FromSeq uint64
	ToSeq   uint64
}

// User 是用户资料缓存。
type User struct {
	UID       string
	Nickname  string
	Avatar    string
	Extra     []byte
	UpdatedAt int64
	FetchedAt int64
}

// GroupMember 是群成员缓存。
type GroupMember struct {
	CID        string
	UID        string
	Role       int
	MutedUntil int64
	InviterUID string
	JoinedAt   int64
}

func boolInt(value bool) int {
	if value {
		return 1
	}
	return 0
}
