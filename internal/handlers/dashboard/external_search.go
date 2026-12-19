package dashboard

import (
	"agent-desk/internal/pkg/dto/request"
	"agent-desk/internal/pkg/httpx"
	"agent-desk/internal/pkg/httpx/params"
	"agent-desk/internal/services"
	"github.com/gin-gonic/gin"
)

func AIAgentPostExternalSearch(ctx *gin.Context) {
	operator, err := services.AuthService.Authenticate(ctx)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	var r request.SearchPolicyUpdate
	if err := params.ReadJSON(ctx, &r); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, services.SaveExternalSearchPolicy(operator, r))
}
