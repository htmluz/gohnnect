FROM maven:3.9.6-eclipse-temurin-21 AS build
WORKDIR /app

# Download dependencies
COPY pom.xml .
COPY proto ./proto
# Resolves dependencies and plugins
RUN mvn dependency:go-offline

# Copy source code and build
COPY src ./src
RUN mvn clean package -DskipTests

# Runtime Stage
FROM eclipse-temurin:21-jre
WORKDIR /app

# Copy the fat jar
COPY --from=build /app/target/java-executor-1.0-SNAPSHOT.jar ./executor.jar

# Run the executor
CMD ["java", "-jar", "executor.jar"]
