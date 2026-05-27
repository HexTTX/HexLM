package api

import "hexmlm/internal/services"

func serviceProvider() services.Provider {
	return services.DefaultProvider()
}
