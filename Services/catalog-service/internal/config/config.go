package config

import (
	"errors"
	"strings"

	"github.com/spf13/viper"
)

type CatalogConfig struct {
	APPName    string `mapstructure:"APP_NAME"`
	AppPort    string `mapstructure:"APP_PORT"`
	DBHost     string `mapstructure:"DB_HOST"`
	DBPort     string `mapstructure:"DB_PORT"`
	DBUser     string `mapstructure:"DB_USER"`
	DBPassword string `mapstructure:"DB_PASSWORD"`
	DBName     string `mapstructure:"DB_NAME"`

	MinIOEndpoint      string `mapstructure:"MINIO_ENDPOINT"`
	MinIOAccessKey     string `mapstructure:"MINIO_ACCESS_KEY"`
	MinIOSecretKey     string `mapstructure:"MINIO_SECRET_KEY"`
	MinIOBucket        string `mapstructure:"MINIO_BUCKET"`
	MinIOPublicURL     string `mapstructure:"MINIO_PUBLIC_URL"`
	MinIOUseSSL        bool   `mapstructure:"MINIO_USE_SSL"`
	MinIOPublicBucket  bool   `mapstructure:"MINIO_PUBLIC_BUCKET"`
	MinIOMaxUploadSize int64  `mapstructure:"MINIO_MAX_UPLOAD_SIZE"`
	MinIOAutoProvision bool   `mapstructure:"MINIO_AUTO_PROVISION"`

	IdentitySharedSecret string `mapstructure:"IDENTITY_SHARED_SECRET"`
}

func LoadConfig() (*CatalogConfig, error) {
	viper.SetConfigFile(".env")
	viper.AutomaticEnv()

	if err := viper.ReadInConfig(); err != nil {
		return nil, err
	}

	var config CatalogConfig
	if err := viper.Unmarshal(&config); err != nil {
		return nil, err
	}

	if strings.TrimSpace(config.IdentitySharedSecret) == "" {
		return nil, errors.New("IDENTITY_SHARED_SECRET is required")
	}
	return &config, nil

}
