//System Includes
#include <tuple>
#include <string>

//Project Includes
#include <corvusoft/restbed/byte.hpp>
#include <corvusoft/restbed/string.hpp>
#include <corvusoft/restbed/web_socket_message.hpp>

//External Includes
#include <catch2/catch_all.hpp>
#include <catch2/catch_session.hpp>

//System Namespaces
using std::tuple;
using std::string;
using std::make_tuple;

//Project Namespaces
using restbed::Bytes;
using restbed::String;
using restbed::WebSocketMessage;

//External Namespaces

TEST_CASE( "validate default instance values", "[web_socket_message]" )
{
    const WebSocketMessage opcode_and_byte( WebSocketMessage::OpCode::TEXT_FRAME, String::to_bytes( "test" ) );
    REQUIRE( opcode_and_byte.get_mask( ) == 0 );
    REQUIRE( opcode_and_byte.get_length( ) == 4 );
    REQUIRE( opcode_and_byte.get_extended_length( ) == 0 );
    REQUIRE( opcode_and_byte.get_mask_flag( ) == false );
    REQUIRE( opcode_and_byte.get_final_frame_flag( ) == true );
    REQUIRE( opcode_and_byte.get_data( ) == String::to_bytes( "test" ) );
    REQUIRE( opcode_and_byte.get_reserved_flags( ) == make_tuple( false, false, false ) );
    REQUIRE( opcode_and_byte.get_opcode( ) == WebSocketMessage::OpCode::TEXT_FRAME );
    
    const WebSocketMessage opcode_and_string( WebSocketMessage::OpCode::CONNECTION_CLOSE_FRAME, "Hello, World!" );
    REQUIRE( opcode_and_string.get_mask( ) == 0 );
    REQUIRE( opcode_and_string.get_length( ) == 13 );
    REQUIRE( opcode_and_string.get_extended_length( ) == 0 );
    REQUIRE( opcode_and_string.get_mask_flag( ) == false );
    REQUIRE( opcode_and_string.get_final_frame_flag( ) == true );
    REQUIRE( opcode_and_string.get_data( ) == String::to_bytes( "Hello, World!" ) );
    REQUIRE( opcode_and_string.get_reserved_flags( ) == make_tuple( false, false, false ) );
    REQUIRE( opcode_and_string.get_opcode( ) == WebSocketMessage::OpCode::CONNECTION_CLOSE_FRAME );
    
    const WebSocketMessage opcode_and_byte_and_mask( WebSocketMessage::OpCode::PING_FRAME, String::to_bytes( "C" ), 5655432 );
    REQUIRE( opcode_and_byte_and_mask.get_mask( ) == 5655432 );
    REQUIRE( opcode_and_byte_and_mask.get_length( ) == 1 );
    REQUIRE( opcode_and_byte_and_mask.get_extended_length( ) == 0 );
    REQUIRE( opcode_and_byte_and_mask.get_mask_flag( ) == true );
    REQUIRE( opcode_and_byte_and_mask.get_final_frame_flag( ) == true );
    REQUIRE( opcode_and_byte_and_mask.get_data( ) == String::to_bytes( "C" ) );
    REQUIRE( opcode_and_byte_and_mask.get_reserved_flags( ) == make_tuple( false, false, false ) );
    REQUIRE( opcode_and_byte_and_mask.get_opcode( ) == WebSocketMessage::OpCode::PING_FRAME );
    
    const WebSocketMessage opcode_and_string_and_mask( WebSocketMessage::OpCode::PONG_FRAME, "Corvusoft", 123456789 );
    REQUIRE( opcode_and_string_and_mask.get_mask( ) == 123456789 );
    REQUIRE( opcode_and_string_and_mask.get_length( ) == 9 );
    REQUIRE( opcode_and_string_and_mask.get_extended_length( ) == 0 );
    REQUIRE( opcode_and_string_and_mask.get_mask_flag( ) == true );
    REQUIRE( opcode_and_string_and_mask.get_final_frame_flag( ) == true );
    REQUIRE( opcode_and_string_and_mask.get_data( ) == String::to_bytes( "Corvusoft" ) );
    REQUIRE( opcode_and_string_and_mask.get_reserved_flags( ) == make_tuple( false, false, false ) );
    REQUIRE( opcode_and_string_and_mask.get_opcode( ) == WebSocketMessage::OpCode::PONG_FRAME );
}

TEST_CASE( "validate copy constructor", "[web_socket_message]" )
{
    const WebSocketMessage message( WebSocketMessage::OpCode::TEXT_FRAME );
    
    REQUIRE( message.get_opcode( ) == WebSocketMessage::OpCode::TEXT_FRAME );
}

TEST_CASE( "confirm default destructor throws no exceptions", "[web_socket_message]" )
{
    auto message = new WebSocketMessage( );
    
    REQUIRE_NOTHROW( delete message );
}

TEST_CASE( "validate setters modify default values", "[web_socket_message]" )
{
    WebSocketMessage message;
    message.set_data( String::to_bytes( "Test data." ) );
    message.set_opcode( WebSocketMessage::OpCode::CONTINUATION_FRAME );
    
    REQUIRE( message.get_data( ) == String::to_bytes( "Test data." ) );
    REQUIRE( message.get_opcode( ) == WebSocketMessage::OpCode::CONTINUATION_FRAME );
}

TEST_CASE( "validate length and extended length boundaries are correctly encoded", "[web_socket_message]" )
{
    // RFC 6455 5.2: payload length 0-125 is carried directly in the 7-bit length
    // field; 126 selects a 16-bit extended length (covering 126..65535); 127
    // selects a 64-bit extended length (only required for 65536 and above).

    // 125: largest payload that fits in the 7-bit length field (no extended length).
    string single_byte_max_data( 125, 'a' );
    WebSocketMessage single_byte_max( WebSocketMessage::OpCode::TEXT_FRAME, single_byte_max_data );
    REQUIRE( single_byte_max.get_length( ) == 125 );
    REQUIRE( single_byte_max.get_extended_length( ) == 0 );

    // 126: smallest payload that requires the 16-bit extended length.
    string extended_16bit_min_data( 126, 'x' );
    WebSocketMessage extended_16bit_min( WebSocketMessage::OpCode::TEXT_FRAME, extended_16bit_min_data );
    REQUIRE( extended_16bit_min.get_length( ) == 126 );
    REQUIRE( extended_16bit_min.get_extended_length( ) == 126 );

    // 65534: interior value still within the 16-bit extended length range.
    string extended_16bit_interior_data( 65534, 's' );
    WebSocketMessage extended_16bit_interior( WebSocketMessage::OpCode::TEXT_FRAME, extended_16bit_interior_data );
    REQUIRE( extended_16bit_interior.get_length( ) == 126 );
    REQUIRE( extended_16bit_interior.get_extended_length( ) == 65534 );

    // 65535 (0xFFFF): largest payload representable by the 16-bit extended length.
    // Regression guard: this previously overflowed into the 64-bit (127) encoding.
    string extended_16bit_max_data( 65535, 'Y' );
    WebSocketMessage extended_16bit_max( WebSocketMessage::OpCode::TEXT_FRAME, extended_16bit_max_data );
    REQUIRE( extended_16bit_max.get_length( ) == 126 );
    REQUIRE( extended_16bit_max.get_extended_length( ) == 65535 );

    // 65536: smallest payload that requires the 64-bit extended length.
    string extended_64bit_min_data( 65536, 'Z' );
    WebSocketMessage extended_64bit_min( WebSocketMessage::OpCode::TEXT_FRAME, extended_64bit_min_data );
    REQUIRE( extended_64bit_min.get_length( ) == 127 );
    REQUIRE( extended_64bit_min.get_extended_length( ) == 65536 );
}

int main( int argc, char* argv[] )
{
    return Catch::Session().run( argc, argv );
}
