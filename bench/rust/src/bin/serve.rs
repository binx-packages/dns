//! `serve PORT`: a small server with hickory-server, as Go's in go/load.
use hickory_proto::op::{Metadata, ResponseCode};
use hickory_proto::rr::{rdata::A, Name, RData, Record};
use hickory_server::server::{Request, RequestHandler, ResponseHandler, ResponseInfo, Server};
use hickory_server::zone_handler::MessageResponseBuilder;
use std::time::Duration;
use tokio::net::{TcpListener, UdpSocket};

struct One(Record);

#[async_trait::async_trait]
impl RequestHandler for One {
    async fn handle_request<R: ResponseHandler, T: hickory_server::net::runtime::Time>(
        &self,
        request: &Request,
        mut answer: R,
    ) -> ResponseInfo {
        let mut head = Metadata::response_from_request(&request.metadata);
        head.response_code = ResponseCode::NoError;
        let message = MessageResponseBuilder::from_message_request(request).build(
            head,
            std::iter::once(&self.0),
            [],
            [],
            [],
        );
        answer.send_response(message).await.unwrap()
    }
}

#[tokio::main]
async fn main() {
    let address = format!("127.0.0.1:{}", std::env::args().nth(1).unwrap());
    let name = Name::from_ascii("www.example.test.").unwrap();
    let mut server = Server::new(One(Record::from_rdata(name, 300, RData::A(A::new(192, 0, 2, 10)))));
    server.register_socket(UdpSocket::bind(&address).await.unwrap());
    server.register_listener(TcpListener::bind(&address).await.unwrap(), Duration::from_secs(10), 4096);
    server.block_until_done().await.unwrap();
}
