package core

import "time"

const (
	RoleUser      = "user"
	RoleModerator = "moderator"
)

// User — зарегистрированный пользователь системы.
type User struct {
	ID             int64     `gorm:"column:id;primaryKey"`
	Nickname       string    `gorm:"column:nickname;size:50;not null;uniqueIndex"`
	Email          string    `gorm:"column:email;size:255;not null;uniqueIndex"`
	PasswordHash   string    `gorm:"column:password_hash;size:255;not null"`
	Role           string    `gorm:"column:role;size:10;not null;default:user"`
	StrikesCount   int       `gorm:"column:strikes_count;not null;default:0"`
	IsBanned       bool      `gorm:"column:is_banned;not null;default:false"`
	RegistrationIP string    `gorm:"column:registration_ip;size:45;not null"`
	LastLoginIP    *string   `gorm:"column:last_login_ip;size:45"`
	CreatedAt      time.Time `gorm:"column:created_at;not null"`
}

func (User) TableName() string { return "users" }

// IsModerator сообщает, обладает ли пользователь правами модератора.
func (u *User) IsModerator() bool {
	return u != nil && u.Role == RoleModerator
}