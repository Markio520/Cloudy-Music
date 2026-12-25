package syncclient

import (
	"encoding/json"
	"errors"

	cloud "github.com/Markio520/Cloudy-Music/internal/privatecloud"
)

// maxOrderBatchBytes stays under the server's request limit, leaving room for
// the batch around the updates.
const maxOrderBatchBytes = cloud.MaxSyncRequest - 4096

func orderUpdateSize(u cloud.OrderUpdate) int {
	b, err := json.Marshal(u)
	if err != nil {
		return 0
	}
	return len(b) + 1
}

// orderBatchLen is how many leading updates fit in one request.
func orderBatchLen(updates []cloud.OrderUpdate) int {
	size, most := 0, min(cloud.MaxOrderUpdates, len(updates))
	for i, u := range updates[:most] {
		if size += orderUpdateSize(u); i > 0 && size > maxOrderBatchBytes {
			return i
		}
	}
	return most
}

// BlockedOrder is a playlist order that can never be uploaded as it is.
type BlockedOrder struct {
	ID     string `json:"id"`
	List   string `json:"list"`
	Reason string `json:"reason"`
}

// NextOrderBatch takes the leading updates that fit in one request and says
// how many of updates it went through. Songs whose key the protocol refuses,
// and repeats, are left out of their order; an order that still cannot be
// sent, being too large above all, is reported and skipped so that the
// others go on.
func NextOrderBatch(updates []cloud.OrderUpdate) (batch []cloud.OrderUpdate, blocked []BlockedOrder, used int) {
	size := 0
	for _, u := range updates {
		if len(batch) == cloud.MaxOrderUpdates {
			break
		}
		u.Songs = sendableOrder(u.Songs)
		err := u.Validate()
		n := orderUpdateSize(u)
		if err == nil && n > maxOrderBatchBytes {
			err = errors.New("歌单太大，歌曲顺序无法同步")
		}
		if err != nil {
			blocked = append(blocked, BlockedOrder{ID: u.ID, List: u.List, Reason: err.Error()})
			used++
			continue
		}
		if size += n; size > maxOrderBatchBytes {
			break
		}
		batch = append(batch, u)
		used++
	}
	return batch, blocked, used
}

func sendableOrder(songs []cloud.OrderSong) []cloud.OrderSong {
	out := make([]cloud.OrderSong, 0, len(songs))
	seen := make(map[cloud.OrderSong]bool, len(songs))
	for _, s := range songs {
		if !seen[s] && s.Validate() == nil {
			seen[s] = true
			out = append(out, s)
		}
	}
	return out
}
