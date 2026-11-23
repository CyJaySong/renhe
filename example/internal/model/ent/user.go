// ==========================================================================
// Code generated and maintained by RenHe CLI tool. DO NOT EDIT.
// ==========================================================================

package ent

import (
	"encoding/json"
	"time"

	"github.com/uptrace/bun"
)

// User is the entity for table user.
type User struct {
	bun.BaseModel `bun:"table:user"`
	Id            int64           `bun:"id,pk,autoincrement"`                                                    // 用户id
	Phone         string          `bun:"phone,type:varchar(255),notnull"`                                        // 手机号码,已注销:*#时间戳
	Password      string          `bun:"password,type:varchar(255),notnull,default:''"`                          // 登录密码,已注销账号为空串
	Nickname      string          `bun:"nickname,type:varchar(255),notnull,default:''"`                          // 昵称,已注销账号为:账号已注销
	Avatar        string          `bun:"avatar,type:varchar(255),notnull,default:''"`                            // 头像文件名
	Sex           string          `bun:"sex,type:varchar(1),notnull,default:'u'"`                                // 性别:u代表未知,m代表男性,f代表女性,x代表X性别(少之又少)
	State         bool            `bun:"state,type:boolean,notnull"`                                             // 状态
	CreatedAt     time.Time       `bun:"created_at,type:timestamptz,notnull,nullzero,default:CURRENT_TIMESTAMP"` // 注册时间
	UpdatedAt     time.Time       `bun:"updated_at,type:timestamptz,notnull,nullzero,default:CURRENT_TIMESTAMP"` // 最后修改时间
	DeletedAt     *time.Time      `bun:"deleted_at,type:timestamptz,nullzero,soft_delete"`                       // 删除/注销于
	Other         json.RawMessage `bun:"other,type:jsonb,notnull"`                                               // 其他信息
}
