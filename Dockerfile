FROM golang:1.25-alpine AS build
WORKDIR /src
COPY go.mod *.go ./
ENV CGO_ENABLED=0
RUN go test ./... && go build -trimpath -o /ask-service .

FROM scratch
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/ca-certificates.crt
COPY --from=build /ask-service /ask-service
USER 10001:10001
EXPOSE 5555
ENTRYPOINT ["/ask-service"]
