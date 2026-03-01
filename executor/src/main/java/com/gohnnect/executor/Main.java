package com.gohnnect.executor;

import com.gohnnect.executor.grpc.ExecutorServiceImpl;
import com.gohnnect.executor.grpc.MetricsReporter;
import io.grpc.ManagedChannel;
import io.grpc.ManagedChannelBuilder;
import io.grpc.Server;
import io.grpc.ServerBuilder;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

public class Main {
    private static final Logger logger = LoggerFactory.getLogger(Main.class);

    public static void main(String[] args) throws Exception {
        int port = getEnvInt("EXECUTOR_GRPC_PORT", 9090);
        String poolName = getEnvString("EXECUTOR_POOL_NAME", "community");
        String platformHost = getEnvString("PLATFORM_GRPC_HOST", "localhost");
        int platformPort = getEnvInt("PLATFORM_GRPC_PORT", 9091);
        int platformHttpPort = getEnvInt("PLATFORM_HTTP_PORT", 8080);
        String executorAddress = getEnvString("EXECUTOR_ADDRESS", "localhost:" + port);

        logger.info("Starting Java Executor on port {}", port);
        logger.info("Pool name: {}", poolName);
        logger.info("Platform GRPC address: {}:{}", platformHost, platformPort);
        logger.info("Self executor address: {}", executorAddress);

        Server server = ServerBuilder.forPort(port)
                .addService(new ExecutorServiceImpl())
                .build()
                .start();

        logger.info("Server started, listening on {}", port);

        ManagedChannel channel = ManagedChannelBuilder.forAddress(platformHost, platformPort)
                .usePlaintext()
                .build();

        registerExecutor(platformHost, platformHttpPort, executorAddress, poolName);

        MetricsReporter reporter = new MetricsReporter(channel, executorAddress, poolName);
        reporter.start();

        Runtime.getRuntime().addShutdownHook(new Thread(() -> {
            logger.info("Shutting down Java Executor");
            reporter.stop();
            channel.shutdown();
            server.shutdown();
        }));

        server.awaitTermination();
    }

    private static void registerExecutor(String host, int port, String executorAddress, String poolName) {
        try {
            java.net.http.HttpClient client = java.net.http.HttpClient.newHttpClient();
            String payload = String.format("{\"address\":\"%s\",\"poolName\":\"%s\"}", executorAddress, poolName);
            java.net.http.HttpRequest request = java.net.http.HttpRequest.newBuilder()
                    .uri(java.net.URI.create("http://" + host + ":" + port + "/common/executor/register"))
                    .header("Content-Type", "application/json")
                    .POST(java.net.http.HttpRequest.BodyPublishers.ofString(payload))
                    .build();
            java.net.http.HttpResponse<String> response = client.send(request, java.net.http.HttpResponse.BodyHandlers.ofString());
            if (response.statusCode() >= 200 && response.statusCode() < 300) {
                logger.info("Successfully registered executor with platform: {}", response.body());
            } else {
                logger.warn("Failed to register executor. Status: {}, Body: {}", response.statusCode(), response.body());
            }
        } catch (Exception e) {
            logger.error("Exception during executor registration", e);
        }
    }

    private static String getEnvString(String name, String defaultValue) {
        String val = System.getenv(name);
        return (val != null && !val.trim().isEmpty()) ? val : defaultValue;
    }

    private static int getEnvInt(String name, int defaultValue) {
        String val = System.getenv(name);
        if (val != null && !val.trim().isEmpty()) {
            try {
                return Integer.parseInt(val);
            } catch (NumberFormatException e) {
                return defaultValue;
            }
        }
        return defaultValue;
    }
}
