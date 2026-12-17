package routing

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	v1 "github.com/ifenna-pascal/interactive-presentation/internal/handler/wallet/http/v1"
	"github.com/ifenna-pascal/interactive-presentation/pkg/middleware"
	"github.com/ifenna-pascal/interactive-presentation/platform/routers"
)

// WalletRouting returns the routes that link wallets to players and hand the
// host the signed result. Linking is public but needs the player's token and
// a wallet signature; the settlement is owner-only.
func WalletRouting(handler v1.WalletHandler, auth gin.HandlerFunc) []routers.Route {
	return []routers.Route{
		{Method: http.MethodPost, Path: "/presentations/:presentation_id/players/:player_id/wallet", Handle: handler.LinkWalletHandler,
			MiddleWares: []gin.HandlerFunc{middleware.RateLimit(60, time.Minute), middleware.ContentTypeChecker()}},
		{Method: http.MethodGet, Path: "/presentations/:presentation_id/players/:player_id/wallet", Handle: handler.GetWalletHandler},
		{Method: http.MethodGet, Path: "/presentations/:presentation_id/settlement", Handle: handler.SettlementHandler,
			MiddleWares: []gin.HandlerFunc{auth}},
	}
}
