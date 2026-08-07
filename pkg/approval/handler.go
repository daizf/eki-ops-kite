package approval

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
	"github.com/zxh326/kite/pkg/model"
)

type Handler struct{}

func NewHandler() *Handler {
	return &Handler{}
}

func (h *Handler) Create(c *gin.Context) {
	user := c.MustGet("user").(model.User)

	var input CreateApprovalInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	req, err := Create(c, user, input)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"approval": req})
}

func (h *Handler) List(c *gin.Context) {
	user := c.MustGet("user").(model.User)

	page := parsePositiveInt(c.Query("page"), 1)
	size := parsePositiveInt(c.Query("size"), 20)
	status := strings.TrimSpace(c.Query("status"))
	search := strings.TrimSpace(c.Query("search"))
	cluster := strings.TrimSpace(c.Query("cluster"))

	filter := ListFilter{
		Page:    page,
		Size:    size,
		Status:  status,
		Search:  search,
		Cluster: cluster,
	}

	result, err := List(user, filter)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, result)
}

func (h *Handler) Get(c *gin.Context) {
	user := c.MustGet("user").(model.User)
	id := parseUintParam(c, "id")
	if id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	req, err := GetByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "approval not found"})
		return
	}

	if !canAccessApproval(user, req) {
		c.JSON(http.StatusForbidden, gin.H{"error": "no permission to view this request"})
		return
	}

	c.JSON(http.StatusOK, gin.H{"approval": req})
}

func (h *Handler) Cancel(c *gin.Context) {
	user := c.MustGet("user").(model.User)
	id := parseUintParam(c, "id")
	if id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	if err := Cancel(user, id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *Handler) Approve(c *gin.Context) {
	user := c.MustGet("user").(model.User)
	id := parseUintParam(c, "id")
	if id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	var input ApproveInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := Approve(user, id, input); err != nil {
		var driftErr *VersionDriftError
		if errors.As(err, &driftErr) {
			c.JSON(http.StatusConflict, gin.H{
				"error":         err.Error(),
				"versionDrift":  true,
				"versionStatus": driftErr.Status,
			})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *Handler) Reject(c *gin.Context) {
	user := c.MustGet("user").(model.User)
	id := parseUintParam(c, "id")
	if id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	var input struct {
		Reason string `json:"reason" binding:"required"`
	}
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := Reject(user, id, input.Reason); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *Handler) ForceExecute(c *gin.Context) {
	user := c.MustGet("user").(model.User)
	id := parseUintParam(c, "id")
	if id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	if err := ForceExecute(user, id); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"success": true})
}

func (h *Handler) VersionStatus(c *gin.Context) {
	user := c.MustGet("user").(model.User)
	id := parseUintParam(c, "id")
	if id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	req, err := GetByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "approval not found"})
		return
	}

	if !canAccessApproval(user, req) {
		c.JSON(http.StatusForbidden, gin.H{"error": "no permission"})
		return
	}

	vs, err := CheckVersionStatus(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, vs)
}

func (h *Handler) Diff(c *gin.Context) {
	user := c.MustGet("user").(model.User)
	id := parseUintParam(c, "id")
	if id == 0 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}

	req, err := GetByID(id)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "approval not found"})
		return
	}

	if !canAccessApproval(user, req) {
		c.JSON(http.StatusForbidden, gin.H{"error": "no permission"})
		return
	}

	diff, err := GetDiff(id)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, diff)
}

func (h *Handler) ListAssignees(c *gin.Context) {
	assignees, err := ListAssignees()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"assignees": assignees})
}

func (h *Handler) PendingCount(c *gin.Context) {
	user := c.MustGet("user").(model.User)

	var count int64
	query := model.DB.Model(&model.ApprovalRequest{}).Where("status = ?", string(model.ApprovalPending))

	if !userIsAdmin(user) {
		if userIsApprover(user) {
			query = query.Where("assignee_id = ? OR requester_id = ?", user.ID, user.ID)
		} else {
			query = query.Where("requester_id = ?", user.ID)
		}
	}

	query.Count(&count)
	c.JSON(http.StatusOK, gin.H{"count": count})
}

func parseUintParam(c *gin.Context, param string) uint {
	val := c.Param(param)
	id, err := strconv.ParseUint(val, 10, 64)
	if err != nil {
		return 0
	}
	return uint(id)
}

func parsePositiveInt(s string, def int) int {
	if s == "" {
		return def
	}
	v, err := strconv.Atoi(s)
	if err != nil || v < 1 {
		return def
	}
	return v
}
