ARG BUILD_FROM

FROM golang:1.22-alpine AS build

RUN mkdir /src
WORKDIR /src
COPY . /src

RUN CGO_ENABLED=0 go build -o /button-rectifier .

FROM $BUILD_FROM

WORKDIR /

# Copy data for add-on
COPY --from=build /src/run.sh /button-rectifier /
RUN chmod a+x /run.sh /button-rectifier

CMD [ "/run.sh" ]
