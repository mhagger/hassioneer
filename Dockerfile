ARG BUILD_FROM

FROM golang:1.25-alpine AS build

RUN mkdir /src
WORKDIR /src
COPY . /src

RUN CGO_ENABLED=0 go build -o bin/hassioneer ./cmd/hassioneer

FROM $BUILD_FROM

# Copy data for add-on
COPY --from=build /src/run.sh /src/bin/hassioneer /
RUN chmod a+x /run.sh /hassioneer

CMD [ "/run.sh" ]
