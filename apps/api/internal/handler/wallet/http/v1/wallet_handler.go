package v1

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"github.com/ifenna-pascal/interactive-presentation/internal/constant/model"
	"github.com/ifenna-pascal/interactive-presentation/internal/handler/respond"
	"github.com/ifenna-pascal/interactive-presentation/internal/module/wallet"
	"github.com/ifenna-pascal/interactive-presentation/pkg/middleware"
	"github.com/sirupsen/logrus"
)

// LinkWalletRequest is the body for linking a wallet to a player.
type LinkWalletRequest struct {
	PlayerToken string `json:"player_token" binding:"required" example:"q3Yx..."`
	// WalletAddress is the wallet that paid into the pool.
	WalletAddress string `json:"wallet_address" binding:"required" example:"0x70997970C51812dc3A010C7d01b50e0d17dc79C8"`
	// Signature is the wallet's signature (personal_sign) of the link message.
	Signature string `json:"signature" binding:"required" example:"0x..."`
}

// WalletResponse is a player's linked wallet.
type WalletResponse struct {
	WalletAddress string `json:"wallet_address" example:"0x70997970c51812dc3a010c7d01b50e0d17dc79c8"`
}

type WalletHandler interface {
	LinkWalletHandler(c *gin.Context)
	GetWalletHandler(c *gin.Context)
	SettlementHandler(c *gin.Context)
}

type walletHandler struct {
	logger  *logrus.Logger
	useCase *wallet.Service
}

func NewWalletHandler(logger *logrus.Logger, useCase *wallet.Service) WalletHandler {
	return walletHandler{logger: logger, useCase: useCase}
}

// LinkWalletHandler godoc
//
//	@Summary		Link a wallet to a player
//	@Description	After staking on-chain, the player signs the link message (see `wallet.LinkMessage`) with their wallet and sends the signature with their player token. The server checks the token, the signature, and that the wallet joined the pool on-chain.
//	@Tags			wallets
//	@Accept			json
//	@Produce		json
//	@Param			presentation_id	path		string				true	"Presentation ID"	Format(uuid)
//	@Param			player_id		path		string				true	"Player ID"			Format(uuid)
//	@Param			link			body		LinkWalletRequest	true	"Proof of ownership"
//	@Success		200				{object}	WalletResponse
//	@Failure		400				{object}	model.ErrorResponse	"Bad address or signature"
//	@Failure		403				{object}	model.ErrorResponse	"Wrong player token, or the signature is not from this wallet"
//	@Failure		409				{object}	model.ErrorResponse	"Wallet or player already linked, or the wallet has not staked"
//	@Router			/presentations/{presentation_id}/players/{player_id}/wallet [post]
func (server walletHandler) LinkWalletHandler(c *gin.Context) {
	presentationID, ok := respond.UUIDParam(c, "presentation_id")
	if !ok {
		return
	}
	playerID, ok := respond.UUIDParam(c, "player_id")
	if !ok {
		return
	}
	var body LinkWalletRequest
	if err := c.ShouldBindJSON(&body); err != nil {
		respond.BadBody(c, err)
		return
	}
	address, err := server.useCase.BindWallet(c.Request.Context(), wallet.BindInput{
		PresentationID: presentationID.String(),
		PlayerID:       playerID.String(),
		PlayerToken:    body.PlayerToken,
		Wallet:         body.WalletAddress,
		Signature:      body.Signature,
	})
	if err != nil {
		respond.Error(c, server.logger, err)
		return
	}
	c.JSON(http.StatusOK, WalletResponse{WalletAddress: address})
}

// GetWalletHandler godoc
//
//	@Summary		Get a player's linked wallet
//	@Description	Wallet addresses are public on-chain, so no token is needed.
//	@Tags			wallets
//	@Produce		json
//	@Param			presentation_id	path		string	true	"Presentation ID"	Format(uuid)
//	@Param			player_id		path		string	true	"Player ID"			Format(uuid)
//	@Success		200				{object}	WalletResponse
//	@Failure		404				{object}	model.ErrorResponse	"No wallet linked"
//	@Router			/presentations/{presentation_id}/players/{player_id}/wallet [get]
func (server walletHandler) GetWalletHandler(c *gin.Context) {
	presentationID, ok := respond.UUIDParam(c, "presentation_id")
	if !ok {
		return
	}
	playerID, ok := respond.UUIDParam(c, "player_id")
	if !ok {
		return
	}
	address, err := server.useCase.WalletOf(c.Request.Context(), presentationID.String(), playerID.String())
	if err != nil {
		respond.Error(c, server.logger, err)
		return
	}
	c.JSON(http.StatusOK, WalletResponse{WalletAddress: address})
}

// SettlementHandler godoc
//
//	@Summary		Get the signed result for the pool contract
//	@Description	Owner only, after the presentation finished. Returns the winners, their scores and a signature the host sends to `settlePool`. The contract computes each prize from the scores, so nothing here can pay more than the pool holds.
//	@Tags			wallets
//	@Produce		json
//	@Security		BearerAuth
//	@Param			presentation_id	path		string	true	"Presentation ID"	Format(uuid)
//	@Success		200				{object}	wallet.Settlement
//	@Failure		403				{object}	model.ErrorResponse	"Not the owner"
//	@Failure		409				{object}	model.ErrorResponse	"No pool, not finished, or a winner has no wallet"
//	@Router			/presentations/{presentation_id}/settlement [get]
func (server walletHandler) SettlementHandler(c *gin.Context) {
	userID, _ := middleware.AuthUserID(c)
	presentationID, ok := respond.UUIDParam(c, "presentation_id")
	if !ok {
		return
	}
	result, err := server.useCase.Settlement(c.Request.Context(), userID.String(), presentationID.String())
	if err != nil {
		respond.Error(c, server.logger, err)
		return
	}
	c.JSON(http.StatusOK, result)
}

// model is imported for the swagger annotations above.
var _ model.ErrorResponse
