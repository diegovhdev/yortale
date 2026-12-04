package follows

import (
	"context"
	"errors"

	"github.com/diegovhdev/yortale/internal/auth"
)

type store interface {
	Follow(ctx context.Context, followerID, followedID int64) error
	Unfollow(ctx context.Context, followerID, followedID int64) error
	Stats(ctx context.Context, followedID, viewerID int64) (followers int64, following bool, err error)
}

// userFinder busca al usuario que se quiere seguir. Lo cumple *auth.Service.
type userFinder interface {
	UserByUsername(ctx context.Context, username string) (auth.User, error)
}

type Service struct {
	store store
	users userFinder
}

func NewService(store store, users userFinder) *Service {
	return &Service{store: store, users: users}
}

// ProfileBox es el bloque de seguidores del perfil de owner tal como lo ve viewer (nil si es un
// visitante).
func (s *Service) ProfileBox(ctx context.Context, viewer *auth.User, owner auth.User) (Box, error) {
	b := Box{Username: owner.Username, Visitor: viewer == nil, IsOwner: viewer != nil && viewer.ID == owner.ID}
	var viewerID int64
	if viewer != nil {
		viewerID = viewer.ID
	}
	var err error
	if b.Followers, b.Following, err = s.store.Stats(ctx, owner.ID, viewerID); err != nil {
		return Box{}, err
	}
	return b, nil
}

// SetFollow hace que viewer siga a username (on) o deje de seguirle, y devuelve el bloque de
// seguidores al día. Devuelve ErrNotFound si la cuenta no existe y ErrSelfFollow si es la suya;
// en este caso, el bloque va igualmente (con su Username), para mostrar el error en él.
func (s *Service) SetFollow(ctx context.Context, viewer *auth.User, username string, on bool) (Box, error) {
	target, err := s.users.UserByUsername(ctx, username)
	if errors.Is(err, auth.ErrNotFound) {
		return Box{}, ErrNotFound
	}
	if err != nil {
		return Box{}, err
	}
	if target.ID == viewer.ID {
		b, err := s.ProfileBox(ctx, viewer, target)
		if err != nil {
			return Box{}, err
		}
		return b, ErrSelfFollow
	}
	if on {
		err = s.store.Follow(ctx, viewer.ID, target.ID)
	} else {
		err = s.store.Unfollow(ctx, viewer.ID, target.ID)
	}
	if err != nil {
		return Box{Username: target.Username, Following: !on, Followers: -1}, err
	}
	return s.ProfileBox(ctx, viewer, target)
}
