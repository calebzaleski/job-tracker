FROM golang:1-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
COPY static ./static
RUN CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /job-tracker .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /job-tracker /job-tracker
ENV ADDR=0.0.0.0:8010 DATA_DIR=/app/data
EXPOSE 8010
CMD ["/job-tracker"]
