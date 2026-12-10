package main

import (
	"github.com/openbao/go-kms-wrapping/plugin/v2"
	wrapping "github.com/openbao/go-kms-wrapping/v2"
	yandexkms "github.com/zaryanezrya/openbao-yandex-kms"
)

func main() {
	plugin.Serve(&plugin.ServeOpts{
		WrapperFactoryFunc: func() wrapping.Wrapper {
			return yandexkms.NewWrapper()
		},
	})
}
