package dashboard

import (
	"agent-desk/internal/pkg/dto/request"
	"agent-desk/internal/pkg/httpx"
	"agent-desk/internal/pkg/httpx/params"
	"agent-desk/internal/services"
	"github.com/gin-gonic/gin"
)

func KnowledgeEvalPostGrant(ctx *gin.Context)  { changeKnowledgeEvaluationGrant(ctx, false) }
func KnowledgeEvalPostRevoke(ctx *gin.Context) { changeKnowledgeEvaluationGrant(ctx, true) }

func changeKnowledgeEvaluationGrant(ctx *gin.Context, revoke bool) {
	baseID, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	var req struct {
		UserID int64  `json:"userId"`
		Role   string `json:"role"`
	}
	if err := params.ReadJSON(ctx, &req); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	if revoke {
		req.Role = ""
	} else if req.Role == "" {
		httpx.WriteJSON(ctx, httpx.JsonErrorMsg(ctx, "error.eval_grant"))
		return
	}
	err := services.SetKnowledgeEvaluationRole(services.AuthService.GetAuthPrincipal(ctx), req.UserID, baseID, req.Role)
	httpx.WriteJSON(ctx, err)
}

func KnowledgeEvalPostSample(ctx *gin.Context) {
	id, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	var sample request.RetrievalSample
	if err := params.ReadJSON(ctx, &sample); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	result, err := services.CreateEvaluationSample(services.AuthService.GetAuthPrincipal(ctx), id, sample)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, gin.H{"id": result})
}

func KnowledgeEvalPostRun(ctx *gin.Context) {
	base, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	actor := services.AuthService.GetAuthPrincipal(ctx)
	result, err := services.RunEvaluation(ctx.Request.Context(), actor, base)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, result)
}

func KnowledgeEvalGetSummary(ctx *gin.Context) {
	base, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	actor := services.AuthService.GetAuthPrincipal(ctx)
	result, err := services.EvaluationReports(actor, base)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, result)
}

func KnowledgeEvalGetDetail(ctx *gin.Context) {
	base, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	actor := services.AuthService.GetAuthPrincipal(ctx)
	id, ok := httpx.GetPathInt64(ctx, "run")
	if !ok {
		return
	}
	result, err := services.EvaluationDetails(actor, base, id)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, result)
}

func KnowledgeEvalPostExport(ctx *gin.Context) {
	base, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	actor := services.AuthService.GetAuthPrincipal(ctx)
	id, ok := httpx.GetPathInt64(ctx, "run")
	if !ok {
		return
	}
	result, err := services.NewEvaluationExport(actor, base, id)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, result)
}

func KnowledgeEvalGetDownload(ctx *gin.Context) {
	base, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	actor := services.AuthService.GetAuthPrincipal(ctx)
	id, ok := httpx.GetPathInt64(ctx, "export")
	if !ok {
		return
	}
	result, err := services.DownloadEvaluationExport(actor, base, id)
	if err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	ctx.Header("Content-Disposition", "attachment; filename=retrieval-evaluation.csv")
	ctx.Data(200, "text/csv; charset=utf-8", []byte(result))
}

func KnowledgeEvalPostReview(ctx *gin.Context) {
	base, ok := httpx.GetPathInt64(ctx, "id")
	if !ok {
		return
	}
	run, ok := httpx.GetPathInt64(ctx, "run")
	if !ok {
		return
	}
	var review request.EvaluationReview
	if err := params.ReadJSON(ctx, &review); err != nil {
		httpx.WriteJSON(ctx, err)
		return
	}
	httpx.WriteJSON(ctx, services.ReviewEvaluation(services.AuthService.GetAuthPrincipal(ctx), base, run, review))
}
