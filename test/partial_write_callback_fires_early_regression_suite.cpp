/*
 * Regression coverage for SocketImpl partial-write handling.
 *
 * Under large responses or slow peers a single logical write is flushed by asio
 * across several lower-level operations. The completion callback handed to
 * start_write() represents the completion of that ONE logical write, and callers
 * (e.g. Session::close) treat a non-error callback as "the whole payload is on the
 * wire" and immediately close the socket. The callback must therefore fire exactly
 * once - only when the entire payload has been flushed, or when the write finally
 * fails - and never early, mid-flush.
 *
 * These tests drive SocketImpl over a real loopback socket pair so the asio write
 * machinery (not a mock) exercises the partial-write code path.
 */

//System Includes
#include <chrono>
#include <cstddef>
#include <memory>
#include <vector>
#include <functional>
#include <system_error>

//Project Includes
#include <restbed>
#include <corvusoft/restbed/detail/socket_impl.hpp>

//External Includes
#include <asio.hpp>
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::byte;
using std::size_t;
using std::vector;
using std::error_code;
using std::shared_ptr;
using std::make_shared;
using std::chrono::seconds;

//Project Namespaces
using restbed::Bytes;
using restbed::detail::SocketImpl;

//External Namespaces
using asio::io_context;
using asio::ip::tcp;

namespace
{
    //Build a pair of connected loopback sockets. Listen, connect, then accept: on
    //loopback the kernel completes the handshake into the listen backlog, so this
    //resolves synchronously without an extra thread.
    void make_socket_pair( io_context& io, shared_ptr< tcp::socket >& client, shared_ptr< tcp::socket >& server )
    {
        tcp::acceptor acceptor( io, tcp::endpoint( tcp::v4( ), 0 ) );
        const auto port = acceptor.local_endpoint( ).port( );

        client = make_shared< tcp::socket >( io );
        server = make_shared< tcp::socket >( io );

        client->connect( tcp::endpoint( asio::ip::address_v4::loopback( ), port ) );
        acceptor.accept( *server );
    }

    Bytes make_payload( const size_t size )
    {
        Bytes payload( size );

        for ( size_t index = 0; index < payload.size( ); ++index )
        {
            payload[ index ] = static_cast< byte >( index & 0xFF );
        }

        return payload;
    }
}

TEST_CASE( "a single logical write reports completion exactly once after the full payload is delivered", "[socket]" )
{
    io_context io;
    shared_ptr< tcp::socket > client;
    shared_ptr< tcp::socket > server;
    make_socket_pair( io, client, server );

    //SocketImpl is the writer; the bare client socket is the draining peer.
    auto writer = make_shared< SocketImpl >( io, server );
    writer->set_timeout( seconds( 30 ) );

    //Large enough to span many internal write operations - the "large response" case.
    const auto payload = make_payload( 4 * 1024 * 1024 );

    int callback_count = 0;
    error_code callback_error;
    size_t callback_length = 0;

    writer->start_write( payload, [ &callback_count, &callback_error, &callback_length ]( const error_code & error, size_t length )
    {
        ++callback_count;
        callback_error = error;
        callback_length = length;
    } );

    //Peer reads exactly the payload back off the wire.
    vector< byte > received( payload.size( ) );
    error_code read_error;
    size_t read_length = 0;

    asio::async_read( *client, asio::buffer( received ), asio::transfer_exactly( payload.size( ) ),
                      [ &read_error, &read_length ]( const error_code & error, size_t length )
    {
        read_error = error;
        read_length = length;
    } );

    io.run( );

    //One logical write -> exactly one callback...
    REQUIRE( callback_count == 1 );
    //...reported as success only once everything was flushed...
    REQUIRE_FALSE( callback_error );
    REQUIRE( callback_length == payload.size( ) );
    //...and the peer received every byte intact (no truncation from an early close).
    REQUIRE_FALSE( read_error );
    REQUIRE( read_length == payload.size( ) );
    REQUIRE( received == payload );
}

TEST_CASE( "a single logical write reports completion exactly once when the write ultimately fails", "[socket]" )
{
    io_context io;
    shared_ptr< tcp::socket > client;
    shared_ptr< tcp::socket > server;
    make_socket_pair( io, client, server );

    //Constrain the writer's send buffer so a large payload cannot be flushed in one
    //shot; the flush stalls and then fails once the peer is gone, forcing the
    //partial-write/retry path that previously fired the callback repeatedly.
    server->set_option( asio::socket_base::send_buffer_size( 2048 ) );
    client->set_option( asio::socket_base::receive_buffer_size( 2048 ) );

    auto writer = make_shared< SocketImpl >( io, server );
    //Generous timeout: the failure must originate from the dead peer, not a timeout
    //abort (aborted writes intentionally suppress the callback).
    writer->set_timeout( seconds( 30 ) );

    //Tear the peer down so the writer's flush can never complete.
    client->close( );

    const Bytes payload( 4 * 1024 * 1024, static_cast< byte >( 0x7F ) );

    int callback_count = 0;

    writer->start_write( payload, [ &callback_count ]( const error_code &, size_t )
    {
        ++callback_count;
    } );

    //Bounded so a hang fails loudly instead of stalling the suite. The failing write
    //resolves well within this window on loopback, leaving no outstanding work.
    io.run_for( seconds( 5 ) );

    //Before the fix the retry loop invoked the callback once per attempt; it must now
    //fire exactly once, at final failure.
    REQUIRE( callback_count == 1 );
}

int main( int argc, char* argv[] )
{
    return Catch::Session( ).run( argc, argv );
}
