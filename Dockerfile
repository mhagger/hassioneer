ARG BUILD_FROM

FROM golang:1.25-alpine AS build

RUN mkdir /src
WORKDIR /src
COPY . /src

RUN CGO_ENABLED=0 go build -o /hassioneer ./cmd/hassioneer

FROM $BUILD_FROM

WORKDIR /

# Copy data for add-on
COPY --from=build /src/run.sh /src/hassioneer.yaml /hassioneer /
RUN chmod a+x /run.sh /hassioneer

CMD [ "/run.sh" ]
