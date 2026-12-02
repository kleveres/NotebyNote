package core

// Tag — метка для фильтрации заметок.
type Tag struct {
	ID   int64  `gorm:"column:id;primaryKey"`
	Name string `gorm:"column:name;size:40;not null;uniqueIndex"`
}

func (Tag) TableName() string { return "tags" }