package model

// UserMCPTool 是远程 MCP 服务发现到的工具及当前账号的授权状态。
type UserMCPTool struct {
	Name          string `json:"name"`
	Title         string `json:"title,omitempty"`
	Description   string `json:"description,omitempty"`
	InputSchema   string `json:"inputSchema,omitempty" gorm:"type:text"`
	Enabled       bool   `json:"enabled"`
	Blocked       bool   `json:"blocked"`
	BlockedReason string `json:"blockedReason,omitempty"`
	ReadOnly      bool   `json:"readOnly,omitempty"`
	Destructive   bool   `json:"destructive,omitempty"`
}

// UserMCPServer 保存用户自行接入的远程 MCP 服务配置，鉴权凭据仅在服务端加密保存。
type UserMCPServer struct {
	ID                  string        `json:"id" gorm:"primaryKey;size:64"`
	UserID              string        `json:"userId" gorm:"size:64;not null;index"`
	Name                string        `json:"name" gorm:"size:100;not null"`
	Endpoint            string        `json:"endpoint" gorm:"size:1024;not null"`
	AuthType            string        `json:"authType" gorm:"size:16;not null;default:none"`
	AuthHeader          string        `json:"authHeader" gorm:"size:64;not null;default:''"`
	CredentialEncrypted string        `json:"-" gorm:"type:text;not null"`
	CredentialHint      string        `json:"credentialHint" gorm:"size:64;not null"`
	Tools               []UserMCPTool `json:"tools" gorm:"serializer:json;type:text"`
	Enabled             bool          `json:"enabled" gorm:"not null;default:true"`
	ServerName          string        `json:"serverName" gorm:"size:128;not null;default:''"`
	ServerVersion       string        `json:"serverVersion" gorm:"size:64;not null;default:''"`
	ProtocolVersion     string        `json:"protocolVersion" gorm:"size:32;not null;default:''"`
	LastStatus          string        `json:"lastStatus" gorm:"size:16;not null;default:''"`
	LastError           string        `json:"lastError" gorm:"size:256;not null;default:''"`
	LastTestedAt        string        `json:"lastTestedAt" gorm:"size:64;not null;default:''"`
	CreatedAt           string        `json:"createdAt" gorm:"size:64"`
	UpdatedAt           string        `json:"updatedAt" gorm:"size:64"`
}
