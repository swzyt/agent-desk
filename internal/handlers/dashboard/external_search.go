package dashboard

import (
	"agent-desk/internal/pkg/dto/request"
	"agent-desk/internal/pkg/httpx"
	"agent-desk/internal/pkg/httpx/params"
	"agent-desk/internal/services"
	"github.com/gin-gonic/gin"
	"strconv"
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

func AIAgentGetExternalSearch(ctx *gin.Context) {
	operator, err := services.AuthService.Authenticate(ctx)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	id, err := strconv.ParseInt(ctx.Query("agent_id"), 10, 64)
	if err != nil || id <= 0 {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "search.invalid"))
		return
	}
	result, err := services.ReadAgentSearchSettings(operator, id)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, result)
}
