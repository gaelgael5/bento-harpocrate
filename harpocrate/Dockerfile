FROM golang:1.22 AS build
WORKDIR /src
COPY . .
RUN go mod download
RUN CGO_ENABLED=0 go build -trimpath -o /bento ./example

FROM gcr.io/distroless/static-debian12
COPY --from=build /bento /bento
EXPOSE 4195
ENTRYPOINT ["/bento"]
