/*
 * Copyright 2013-2026, Corvusoft Ltd, All Rights Reserved.
 *
 * Regression test: SocketImpl::write() must invoke the user callback exactly
 * once per logical write, reporting the cumulative byte count.  Previously,
 * the callback fired on every partial-write attempt with only the bytes from
 * that single send(), causing Session::close() to tear down the socket while
 * data was still outstanding.
 */

//System Includes
#include <chrono>
#include <thread>
#include <atomic>
#include <memory>
#include <cstdint>
#include <cstring>
#include <functional>
#include <system_error>

//Project Includes
#include <corvusoft/restbed/byte.hpp>
#include <corvusoft/restbed/detail/socket_impl.hpp>

//External Includes
#include <asio.hpp>
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::byte;
using std::size_t;
using std::atomic;
using std::thread;
using std::function;
using std::shared_ptr;
using std::make_shared;
using std::error_code;
using std::chrono::milliseconds;

//Project Namespaces
using restbed::Bytes;
using restbed::detail::SocketImpl;

//External Namespaces
using asio::ip::tcp;
using asio::io_context;

static constexpr size_t LARGE_PAYLOAD = 512 * 1024;  // 512 KiB

static Bytes make_payload( size_t size )
{
    Bytes data( size );
    for ( size_t i = 0; i < size; ++i )
    {
        data[ i ] = static_cast< byte >( i & 0xFF );
    }
    return data;
}

// Create a connected TCP socket pair via loopback.
static std::pair< shared_ptr< tcp::socket >, shared_ptr< tcp::socket > >
make_connected_pair( io_context& io )
{
    tcp::acceptor acceptor( io, tcp::endpoint( asio::ip::address_v4::loopback(), 0 ) );
    acceptor.listen( 1 );

    auto client = make_shared< tcp::socket >( io );
    client->connect( acceptor.local_endpoint() );

    auto server = make_shared< tcp::socket >( io );
    acceptor.accept( *server );

    return { server, client };
}

// RAII helper: runs an io_context on a background thread.
struct io_runner
{
    io_context& io;
    asio::executor_work_guard< asio::io_context::executor_type > work;
    thread t;

    io_runner( io_context& ctx )
        : io( ctx )
        , work( asio::make_work_guard( io ) )
        , t( [ this ] { io.run(); } )
    {
    }

    void stop()
    {
        work.reset();
        if ( t.joinable() ) t.join();
    }

    ~io_runner()
    {
        stop();
    }
};

TEST_CASE( "write callback fires exactly once for a full write", "[socket][write]" )
{
    io_context io;
    auto [server, client] = make_connected_pair( io );

    auto socket_impl = make_shared< SocketImpl >( io, server );
    socket_impl->set_timeout( milliseconds( 5000 ) );

    const auto payload = make_payload( LARGE_PAYLOAD );

    atomic< int > callback_count { 0 };
    size_t reported_length = 0;
    error_code reported_error;

    socket_impl->start_write( payload,
        [ & ]( const error_code & ec, size_t length )
        {
            ++callback_count;
            reported_length = length;
            reported_error = ec;
        } );

    // Run the io_context on a background thread so async_write can make progress
    // while we synchronously drain the client side.
    io_runner runner( io );

    Bytes read_buf( LARGE_PAYLOAD );
    size_t total_read = 0;
    while ( total_read < LARGE_PAYLOAD )
    {
        error_code ec;
        auto n = client->read_some(
            asio::buffer( read_buf.data() + total_read, read_buf.size() - total_read ), ec );
        if ( ec ) break;
        total_read += n;
    }

    // Wait for the callback to fire.
    auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds( 5 );
    while ( callback_count.load() == 0 && std::chrono::steady_clock::now() < deadline )
    {
        std::this_thread::sleep_for( milliseconds( 10 ) );
    }

    runner.stop();

    REQUIRE( callback_count.load() == 1 );
    REQUIRE( reported_error == error_code{} );
    REQUIRE( reported_length == LARGE_PAYLOAD );
}

TEST_CASE( "write callback reports cumulative bytes after partial writes", "[socket][write]" )
{
    io_context io;
    auto [server, client] = make_connected_pair( io );

    // Shrink the send buffer to force partial writes on large payloads.
    int sndbuf = 4096;
    setsockopt( server->native_handle(), SOL_SOCKET, SO_SNDBUF,
                reinterpret_cast< const char* >( &sndbuf ), sizeof( sndbuf ) );

    // Also shrink the client receive buffer to increase back-pressure.
    int rcvbuf = 4096;
    setsockopt( client->native_handle(), SOL_SOCKET, SO_RCVBUF,
                reinterpret_cast< const char* >( &rcvbuf ), sizeof( rcvbuf ) );

    auto socket_impl = make_shared< SocketImpl >( io, server );
    socket_impl->set_timeout( milliseconds( 30000 ) );

    const auto payload = make_payload( LARGE_PAYLOAD );

    atomic< int > callback_count { 0 };
    size_t reported_length = 0;
    error_code reported_error;

    socket_impl->start_write( payload,
        [ & ]( const error_code & ec, size_t length )
        {
            ++callback_count;
            reported_length = length;
            reported_error = ec;
        } );

    io_runner runner( io );

    // Slow reader: drain in small chunks to keep back-pressure on the sender.
    Bytes read_buf( LARGE_PAYLOAD );
    size_t total_read = 0;
    while ( total_read < LARGE_PAYLOAD )
    {
        error_code ec;
        auto n = client->read_some(
            asio::buffer( read_buf.data() + total_read,
                          std::min< size_t >( 1024, read_buf.size() - total_read ) ), ec );
        if ( ec ) break;
        total_read += n;
    }

    auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds( 15 );
    while ( callback_count.load() == 0 && std::chrono::steady_clock::now() < deadline )
    {
        std::this_thread::sleep_for( milliseconds( 10 ) );
    }

    runner.stop();

    // The callback must fire exactly once, not once per partial send.
    REQUIRE( callback_count.load() == 1 );

    // On success, the reported length must equal the original payload size.
    if ( !reported_error )
    {
        REQUIRE( reported_length == LARGE_PAYLOAD );
    }

    // The client must have received the complete payload.
    REQUIRE( total_read == LARGE_PAYLOAD );

    // Verify data integrity.
    REQUIRE( read_buf == payload );
}

TEST_CASE( "queued writes each get exactly one callback", "[socket][write]" )
{
    io_context io;
    auto [server, client] = make_connected_pair( io );

    auto socket_impl = make_shared< SocketImpl >( io, server );
    socket_impl->set_timeout( milliseconds( 5000 ) );

    const auto payload1 = make_payload( 8192 );
    const auto payload2 = make_payload( 16384 );

    atomic< int > callback_count { 0 };
    size_t length1 = 0, length2 = 0;

    socket_impl->start_write( payload1,
        [ & ]( const error_code & ec, size_t length )
        {
            ++callback_count;
            length1 = length;
            REQUIRE_FALSE( ec );
        } );

    socket_impl->start_write( payload2,
        [ & ]( const error_code & ec, size_t length )
        {
            ++callback_count;
            length2 = length;
            REQUIRE_FALSE( ec );
        } );

    io_runner runner( io );

    const size_t total_expected = 8192 + 16384;
    Bytes read_buf( total_expected );
    size_t total_read = 0;
    while ( total_read < total_expected )
    {
        error_code ec;
        auto n = client->read_some(
            asio::buffer( read_buf.data() + total_read, read_buf.size() - total_read ), ec );
        if ( ec ) break;
        total_read += n;
    }

    auto deadline = std::chrono::steady_clock::now() + std::chrono::seconds( 5 );
    while ( callback_count.load() < 2 && std::chrono::steady_clock::now() < deadline )
    {
        std::this_thread::sleep_for( milliseconds( 10 ) );
    }

    runner.stop();

    REQUIRE( callback_count.load() == 2 );
    REQUIRE( length1 == 8192 );
    REQUIRE( length2 == 16384 );
}

TEST_CASE( "write on closed socket invokes callback with error", "[socket][write]" )
{
    io_context io;
    auto [server, client] = make_connected_pair( io );

    auto socket_impl = make_shared< SocketImpl >( io, server );

    // Close the socket before writing.
    socket_impl->close();

    const auto payload = make_payload( 1024 );

    atomic< int > callback_count { 0 };
    error_code reported_error;

    socket_impl->start_write( payload,
        [ & ]( const error_code & ec, size_t )
        {
            ++callback_count;
            reported_error = ec;
        } );

    io.run_for( milliseconds( 500 ) );

    REQUIRE( callback_count.load() == 1 );
    REQUIRE( reported_error == asio::error::not_connected );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
