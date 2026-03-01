package com.gohnnect.executor.grpc;

import com.gohnnect.executor.proto.JavaExecutorGrpc;
import com.gohnnect.executor.proto.MetricsAck;
import com.gohnnect.executor.proto.MetricsPush;
import io.grpc.ManagedChannel;
import io.grpc.stub.StreamObserver;
import org.slf4j.Logger;
import org.slf4j.LoggerFactory;

import java.lang.management.ManagementFactory;
import java.lang.management.MemoryMXBean;
import java.lang.management.MemoryUsage;
import java.lang.management.OperatingSystemMXBean;
import java.util.concurrent.Executors;
import java.util.concurrent.ScheduledExecutorService;
import java.util.concurrent.TimeUnit;

public class MetricsReporter {
    private static final Logger logger = LoggerFactory.getLogger(MetricsReporter.class);

    private final ManagedChannel platformChannel;
    private final String executorAddress;
    private final String poolName;
    private final ScheduledExecutorService scheduler = Executors.newSingleThreadScheduledExecutor();

    private StreamObserver<MetricsPush> requestObserver;

    public MetricsReporter(ManagedChannel platformChannel, String executorAddress, String poolName) {
        this.platformChannel = platformChannel;
        this.executorAddress = executorAddress;
        this.poolName = poolName;
    }

    public void start() {
        JavaExecutorGrpc.JavaExecutorStub stub = JavaExecutorGrpc.newStub(platformChannel);
        
        requestObserver = stub.reportMetrics(new StreamObserver<MetricsAck>() {
            @Override
            public void onNext(MetricsAck value) {
            }

            @Override
            public void onError(Throwable t) {
                logger.error("Error pushing metrics to platform", t);
            }

            @Override
            public void onCompleted() {
                logger.info("Metrics stream completed by platform");
            }
        });

        sendMetrics();
        scheduler.scheduleAtFixedRate(this::sendMetrics, 30, 30, TimeUnit.SECONDS);
    }

    public void stop() {
        scheduler.shutdownNow();
        if (requestObserver != null) {
            try {
                requestObserver.onCompleted();
            } catch (Exception e) {
            }
        }
    }

    private void sendMetrics() {
        try {
            MemoryMXBean memoryBean = ManagementFactory.getMemoryMXBean();
            MemoryUsage heapUsage = memoryBean.getHeapMemoryUsage();
            
            double cpuPercent = 0.0;
            try {
                OperatingSystemMXBean osBean = ManagementFactory.getOperatingSystemMXBean();
                if (osBean instanceof com.sun.management.OperatingSystemMXBean) {
                    cpuPercent = ((com.sun.management.OperatingSystemMXBean) osBean).getProcessCpuLoad() * 100.0;
                }
            } catch (Throwable t) {
            }

            int threadCount = ManagementFactory.getThreadMXBean().getThreadCount();

            Runtime runtime = Runtime.getRuntime();
            long totalMemoryBytes = runtime.totalMemory();
            long freeMemoryBytes = runtime.freeMemory();
            long usedMemoryBytes = totalMemoryBytes - freeMemoryBytes;
            long maxMemoryBytes = runtime.maxMemory();

            MetricsPush push = MetricsPush.newBuilder()
                    .setExecutorAddress(executorAddress)
                    .setPoolName(poolName)
                    .setStatus("HEALTHY")
                    .setCpuPercent(cpuPercent)
                    .setMemoryUsedBytes(usedMemoryBytes)
                    .setMemoryLimitBytes(maxMemoryBytes)
                    .setJvmHeapUsed(heapUsage.getUsed())
                    .setJvmHeapMax(heapUsage.getMax())
                    .setThreadCount(threadCount)
                    .setTimestampMs(System.currentTimeMillis())
                    .build();

            requestObserver.onNext(push);
        } catch (Exception e) {
            logger.error("Failed to collect or send metrics", e);
        }
    }
}