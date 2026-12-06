package project

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"gorm.io/gorm"

	"github.com/rpicx-open/backend/internal/model"
)

// S-08 回归：项目 admin 不得把 owner 降级（原缺陷：AddMember 命中「成员已存在」分支时
// 直接 Update role，可把 owner 改成 viewer，导致原 owner 被锁出、admin 接管项目）。
func TestAddMemberCannotDemoteOwner(t *testing.T) {
	svc, db, owner, projectID := newTestService(t)
	ctx := context.Background()

	admin := uuid.New()
	if err := db.Create(&model.ProjectMember{ProjectID: projectID, UserID: admin, Role: model.ProjectRoleAdmin}).Error; err != nil {
		t.Fatal(err)
	}

	// 项目 admin 试图把 owner 的 user_id 当作「新成员」提交，取 viewer 角色。
	if err := svc.AddMember(ctx, projectID, admin, owner, model.ProjectRoleViewer); err == nil {
		t.Fatal("admin 降级 owner 必须被拒绝（S-08 回归）")
	}

	// 数据库中的 owner 角色必须仍然是 owner。
	var role string
	if err := db.Model(&model.ProjectMember{}).
		Where("project_id = ? AND user_id = ?", projectID, owner).
		Select("role").Row().Scan(&role); err != nil && err != gorm.ErrRecordNotFound {
		t.Fatal(err)
	}
	if role != model.ProjectRoleOwner {
		t.Fatalf("owner 角色被改写为 %q，必须保持 owner", role)
	}

	// 对照：owner 本人转让所有权仍应可用（修复不得破坏既有合法路径）。
	newOwner := uuid.New()
	if err := svc.AddMember(ctx, projectID, owner, newOwner, model.ProjectRoleDeveloper); err != nil {
		t.Fatalf("owner 添加成员应仍被允许：%v", err)
	}
	// admin 降级普通 developer 成员仍应被允许（合法管理动作不能被一刀切堵死）。
	if err := svc.AddMember(ctx, projectID, owner, newOwner, model.ProjectRoleViewer); err != nil {
		t.Fatalf("变更普通成员角色应仍被允许：%v", err)
	}
}

// S-08 回归：owner 也不能借 AddMember 自我降级（唯一合法出口是 TransferOwnership）。
func TestAddMemberCannotSelfDemoteOwner(t *testing.T) {
	svc, _, owner, projectID := newTestService(t)
	if err := svc.AddMember(context.Background(), projectID, owner, owner, model.ProjectRoleViewer); err == nil {
		t.Fatal("owner 通过 AddMember 自我降级必须被拒绝")
	}
}
