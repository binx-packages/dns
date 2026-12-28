//! What Rust's hickory-proto makes of messages: a line of hex in, and what it writes after
//! reading it out, or "-" when it refuses it. compare.sh uses it.
use hickory_proto::op::Message;
use std::io::{stdin, BufRead};

fn main() {
    for line in stdin().lock().lines() {
        let l = line.unwrap();
        let bytes: Vec<u8> = (0..l.len() / 2)
            .map(|i| u8::from_str_radix(&l[2 * i..2 * i + 2], 16).unwrap())
            .collect();
        match Message::from_vec(&bytes).ok().and_then(|m| m.to_vec().ok()) {
            Some(out) => println!("{}", out.iter().map(|b| format!("{b:02x}")).collect::<String>()),
            None => println!("-"),
        }
    }
}
