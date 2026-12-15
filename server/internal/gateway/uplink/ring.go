package uplink

import (
	"sort"
	"strconv"
)

// defaultVnodes 是每个 Logic 实例在哈希环上的虚拟节点数。
// 160 左右时 3~10 个实例的 key 分布标准差已足够小。
const defaultVnodes = 160

// Instance 是一个 Logic 实例。ID 在集群内唯一（通常来自 etcd 注册的
// 实例名），Addr 是 gRPC 地址（host:port）。
type Instance struct {
	ID   string
	Addr string
}

type ringPoint struct {
	hash uint64
	inst Instance
}

// Ring 是 uid → Logic 实例的一致性哈希环（不可变，更新时整体替换）。
//
// 每个实例放置 vnodes 个虚拟节点，uid 哈希后顺时针找到第一个节点。
// 实例增减时只有落在那段弧上的 uid 会迁移，其余映射不变——这是
// 「实例变化时平滑迁移」的基础。
type Ring struct {
	points []ringPoint
	insts  map[string]Instance
}

// NewRing 构建哈希环。instances 中 ID/Addr 为空或 ID 重复的项会被忽略
// （重复 ID 保留最后一个）；vnodes <= 0 用默认值。
func NewRing(vnodes int, instances []Instance) *Ring {
	if vnodes <= 0 {
		vnodes = defaultVnodes
	}
	uniq := make(map[string]Instance, len(instances))
	for _, in := range instances {
		if in.ID == "" || in.Addr == "" {
			continue
		}
		uniq[in.ID] = in
	}
	ids := make([]string, 0, len(uniq))
	for id := range uniq {
		ids = append(ids, id)
	}
	sort.Strings(ids) // 排序保证同一实例集合构建出的环完全确定

	points := make([]ringPoint, 0, len(ids)*vnodes)
	for _, id := range ids {
		in := uniq[id]
		for i := 0; i < vnodes; i++ {
			h := hash64(in.ID + "#" + strconv.Itoa(i))
			points = append(points, ringPoint{hash: h, inst: in})
		}
	}
	sort.Slice(points, func(i, j int) bool {
		if points[i].hash == points[j].hash {
			return points[i].inst.ID < points[j].inst.ID
		}
		return points[i].hash < points[j].hash
	})
	return &Ring{points: points, insts: uniq}
}

// Lookup 返回 uid 所属的 Logic 实例。环为空时返回 false。
func (r *Ring) Lookup(uid string) (Instance, bool) {
	if r == nil || len(r.points) == 0 {
		return Instance{}, false
	}
	h := hash64(uid)
	idx := sort.Search(len(r.points), func(i int) bool {
		return r.points[i].hash >= h
	})
	if idx == len(r.points) {
		idx = 0 // 超过最后一个点，绕回环首
	}
	return r.points[idx].inst, true
}

// Len 返回环上的实例数。
func (r *Ring) Len() int {
	if r == nil {
		return 0
	}
	return len(r.insts)
}

// Instances 返回环上的实例，按 ID 升序。
func (r *Ring) Instances() []Instance {
	if r == nil || len(r.insts) == 0 {
		return nil
	}
	out := make([]Instance, 0, len(r.insts))
	for _, in := range r.insts {
		out = append(out, in)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out
}

// hash64 是 FNV-1a 64 位哈希（无分配，环构建与每次查找都会调用）。
func hash64(s string) uint64 {
	const (
		offset64 = 14695981039346656037
		prime64  = 1099511628211
	)
	h := uint64(offset64)
	for i := 0; i < len(s); i++ {
		h ^= uint64(s[i])
		h *= prime64
	}
	return h
}
