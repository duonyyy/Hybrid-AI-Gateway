# Runtime configuration

The runnable development slice uses environment variables from the process.
Docker Compose reads the root .env file automatically. Native Go execution uses
shell environment variables and does not read .env.

GATEWAY_MODE accepts disabled or fixture. Native default is disabled. Compose
explicitly selects fixture. A mode such as production is rejected at startup.
Listener variables GATEWAY_ADDR and GATEWAY_MANAGEMENT_ADDR require numeric IPs
and distinct ports. Native defaults are 127.0.0.1:8080 and 127.0.0.1:8081.
