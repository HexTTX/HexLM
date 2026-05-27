package api

import "hexlm/internal/services"

func serviceProvider() services.Provider {
	return services.DefaultProvider()
}
