//! The Rust side of speed.bx, with hickory-proto.
use hickory_proto::op::Message;
use hickory_proto::rr::Name;
use hickory_proto::serialize::txt::Parser;
use std::hint::black_box;
use std::time::{Duration, Instant};

fn wires(name: &str) -> Vec<Vec<u8>> {
    let text = std::fs::read_to_string(format!("bench/data/{name}.hex")).unwrap();
    text.split_whitespace()
        .map(|l| (0..l.len() / 2).map(|i| u8::from_str_radix(&l[2 * i..2 * i + 2], 16).unwrap()).collect())
        .collect()
}

fn show(name: &str, times: usize, each: usize, work: impl Fn()) {
    let mut least = Duration::MAX;
    for _ in 0..12 {
        let start = Instant::now();
        for _ in 0..times {
            work();
        }
        least = least.min(start.elapsed());
    }
    println!("{name:16} {} ns", least.as_nanos() as usize / (times * each));
}

fn main() {
    for name in ["query", "four", "answers"] {
        let all = wires(name);
        let messages: Vec<Message> = all.iter().map(|b| Message::from_vec(b).unwrap()).collect();
        let times = 100_000 / all.len();
        show(&format!("read {name}"), times, all.len(), || {
            for b in &all {
                black_box(Message::from_vec(black_box(b)).unwrap());
            }
        });
        show(&format!("write {name}"), times, all.len(), || {
            for m in &messages {
                black_box(m.to_vec().unwrap());
            }
        });
    }
    let text = std::fs::read_to_string("bench/data/zone.txt").unwrap();
    show("read zone", 3, 20_000, || {
        black_box(Parser::new(text.as_str(), None, Some(Name::root())).parse().unwrap());
    });
}
