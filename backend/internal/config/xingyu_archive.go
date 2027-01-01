package config

import "github.com/spf13/viper"

type XingyuArchiveConfig struct {
	Enabled       bool   `mapstructure:"enabled"`
	R2Endpoint    string `mapstructure:"r2_endpoint"`
	R2Bucket      string `mapstructure:"r2_bucket"`
	R2AccessKey   string `mapstructure:"r2_access_key"`
	R2SecretKey   string `mapstructure:"r2_secret_key"`
	LocalDir      string `mapstructure:"local_dir"`
	RetentionDays int    `mapstructure:"retention_days"`
}

func bindXingyuArchiveEnv() {
	viper.SetDefault("xingyu_archive.enabled", false)
	viper.SetDefault("xingyu_archive.local_dir", "./data/conversation-archive")
	viper.SetDefault("xingyu_archive.retention_days", 180)

	envs := map[string]string{
		"enabled":        "XINGYU_ARCHIVE_ENABLED",
		"r2_endpoint":    "XINGYU_ARCHIVE_R2_ENDPOINT",
		"r2_bucket":      "XINGYU_ARCHIVE_R2_BUCKET",
		"r2_access_key":  "XINGYU_ARCHIVE_R2_ACCESS_KEY",
		"r2_secret_key":  "XINGYU_ARCHIVE_R2_SECRET_KEY",
		"local_dir":      "XINGYU_ARCHIVE_LOCAL_DIR",
		"retention_days": "XINGYU_ARCHIVE_RETENTION_DAYS",
	}

	for key, env := range envs {
		if err := viper.BindEnv("xingyu_archive."+key, env); err != nil {
			panic(err)
		}
	}
}
